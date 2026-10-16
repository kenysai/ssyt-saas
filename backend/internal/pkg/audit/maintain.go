package audit

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

const (
	// DefaultRetentionDays is how long events are kept. MinRetentionDays is the floor: the Cybersecurity Law
	// asks for network logs to be kept at least six months (confirm with compliance before go-live).
	DefaultRetentionDays = 365
	MinRetentionDays     = 180

	// partitionsAhead: the current month and this many following months always exist.
	partitionsAhead = 2

	// MaintainLockKey is the pg advisory lock that makes one instance maintain at a time.
	MaintainLockKey = 7305120251016
)

// NormalizeRetention applies the default and the floor. clamped is true when a too-small value was raised.
func NormalizeRetention(days int) (n int, clamped bool) {
	switch {
	case days <= 0:
		return DefaultRetentionDays, false
	case days < MinRetentionDays:
		return MinRetentionDays, true
	}
	return days, false
}

// Maintainer keeps the monthly partitions of audit_events: it creates the coming months and, past the retention
// period, archives (when ArchiveDir is set) and drops whole old months. Dropping a partition is DDL, so it does
// not collide with the append-only trigger and leaves no bloat.
type Maintainer struct {
	Pool          *pgxpool.Pool
	Recorder      *Recorder // receives the audit.purge event; may be nil
	Log           *zap.Logger
	RetentionDays int
	ArchiveDir    string
}

var partitionName = regexp.MustCompile(`^audit_events_(\d{4})(\d{2})$`)

func monthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func partitionOf(month time.Time) string { return "audit_events_" + month.Format("200601") }

// Run maintains once now and then every 24 hours until ctx is cancelled.
func (m *Maintainer) Run(ctx context.Context) {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		if err := m.RunOnce(ctx, time.Now()); err != nil && ctx.Err() == nil {
			m.logger().Error("audit partition maintenance failed", zap.Error(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (m *Maintainer) logger() *zap.Logger {
	if m.Log == nil {
		return zap.NewNop()
	}
	return m.Log
}

// RunOnce creates the partitions and purges the expired ones, holding the advisory lock so that several
// instances do not do it at the same time.
func (m *Maintainer) RunOnce(ctx context.Context, now time.Time) error {
	conn, err := m.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var got bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, int64(MaintainLockKey)).Scan(&got); err != nil {
		return err
	}
	if !got {
		return nil // another instance is doing it
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, int64(MaintainLockKey))
	}()

	errs := []error{m.ensurePartitions(ctx, now)}
	errs = append(errs, m.purge(ctx, now))
	var inDefault bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM audit_events_default)`).Scan(&inDefault); err == nil && inDefault {
		m.logger().Warn("audit_events_default holds rows: events outside every monthly partition are not purged by retention")
	}
	return errors.Join(errs...)
}

func (m *Maintainer) ensurePartitions(ctx context.Context, now time.Time) error {
	var errs []error
	for i := 0; i <= partitionsAhead; i++ {
		from := monthStart(now).AddDate(0, i, 0)
		to := from.AddDate(0, 1, 0)
		_, err := m.Pool.Exec(ctx, fmt.Sprintf(
			`CREATE TABLE IF NOT EXISTS %s PARTITION OF audit_events FOR VALUES FROM ('%s') TO ('%s')`,
			partitionOf(from), from.Format("2006-01-02 15:04:05+00"), to.Format("2006-01-02 15:04:05+00")))
		if err != nil {
			errs = append(errs, fmt.Errorf("create partition %s: %w", partitionOf(from), err))
		}
	}
	return errors.Join(errs...)
}

// Partitions lists the monthly partitions (first day of each month, UTC).
func (m *Maintainer) Partitions(ctx context.Context) ([]time.Time, error) {
	rows, err := m.Pool.Query(ctx, `SELECT c.relname FROM pg_inherits i
		JOIN pg_class c ON c.oid = i.inhrelid JOIN pg_class p ON p.oid = i.inhparent
		WHERE p.relname = 'audit_events'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if mm := partitionName.FindStringSubmatch(name); mm != nil {
			if t, err := time.Parse("200601", mm[1]+mm[2]); err == nil {
				out = append(out, t)
			}
		}
	}
	return out, rows.Err()
}

func (m *Maintainer) purge(ctx context.Context, now time.Time) error {
	days, clamped := NormalizeRetention(m.RetentionDays)
	if clamped {
		m.logger().Warn("AUDIT_RETENTION_DAYS is below the minimum and was raised", zap.Int("minimum_days", MinRetentionDays))
	}
	cutoff := now.UTC().AddDate(0, 0, -days)
	months, err := m.Partitions(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, month := range months {
		if month.AddDate(0, 1, 0).After(cutoff) {
			continue // the month still holds events inside the retention period
		}
		if err := m.dropPartition(ctx, month, cutoff, days); err != nil {
			errs = append(errs, fmt.Errorf("purge %s: %w", partitionOf(month), err))
		}
	}
	return errors.Join(errs...)
}

func (m *Maintainer) dropPartition(ctx context.Context, month, cutoff time.Time, days int) error {
	name := partitionOf(month) // built from a parsed date: safe to format into DDL
	var rows int64
	if err := m.Pool.QueryRow(ctx, `SELECT count(*) FROM `+name).Scan(&rows); err != nil {
		return err
	}
	archived := ""
	if m.ArchiveDir != "" {
		path, err := m.archive(ctx, name)
		if err != nil {
			return fmt.Errorf("archive: %w", err) // never drop what could not be archived
		}
		archived = path
	}
	tx, err := m.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `ALTER TABLE audit_events DETACH PARTITION `+name); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DROP TABLE `+name); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.logger().Info("audit partition purged", zap.String("partition", name), zap.Int64("rows", rows))
	if m.Recorder != nil {
		details := map[string]any{"partition": name, "rows": rows, "retention_days": days, "cutoff": cutoff.Format(time.RFC3339)}
		if archived != "" {
			details["archive"] = filepath.Base(archived)
		}
		m.Recorder.RecordSync(Event{
			OccurredAt: time.Now(), Category: CategorySecurity, Action: "audit.purge", Outcome: OutcomeSuccess,
			UserID: "system", Resource: "audit", Summary: "expired audit partition dropped", Details: RedactDetails(details),
			RepeatCount: 1,
		})
	}
	return nil
}

// archive writes the partition as gzip-compressed NDJSON (one JSON object per line) and returns the file path.
func (m *Maintainer) archive(ctx context.Context, name string) (string, error) {
	if err := os.MkdirAll(m.ArchiveDir, 0o750); err != nil {
		return "", err
	}
	final := filepath.Join(m.ArchiveDir, name+".ndjson.gz")
	tmp := final + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	gz := gzip.NewWriter(f)
	rows, err := m.Pool.Query(ctx, `SELECT row_to_json(t)::text FROM `+name+` t ORDER BY id`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return "", err
		}
		if _, err := gz.Write([]byte(line + "\n")); err != nil {
			return "", err
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	rows.Close()
	if err := gz.Close(); err != nil {
		return "", err
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		return "", err
	}
	ok = true
	return final, nil
}
