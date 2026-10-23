package report

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// The versions of an insight and the lease that lets one request at a time generate them (rims' design, kept
// whole: it is the most careful part of its reports). A version is a row of recruit_report_insights; the newest
// one is "current" (current_slot = 1, at most one per period). Generating takes a lease on the period in
// recruit_report_insight_locks, so two requests (two browsers, two instances) never call the model for the same period
// at once; a request that finds the period leased waits for the other's result instead of calling the model itself.
// A lease expires after ten minutes, so a crashed request does not block the period for ever. Saving a version
// checks the lease again, inside the transaction that switches the versions: a request that lost its lease (it
// expired and somebody took over) must not promote its result.

const (
	leaseTTLSeconds = 600
	// insightCooldown is how soon after the current version a forced regeneration is refused (every click costs a
	// model call and leaves a version behind).
	insightCooldown = 60 * time.Second
)

// ErrLeaseLost: the generation lost its lease before it could save.
var ErrLeaseLost = errors.New("insight generation lease lost")

// insightKey is the period an insight belongs to, in one language: the versions, the current one, the cool-down and the
// lease are all kept per (period, language), so the Chinese and the English text of a period never replace or read
// each other (two requests in two languages may generate at the same time).
type insightKey struct {
	Period     string
	Start, End time.Time
	Lang       string
}

func (w insightWindow) key(lang string) insightKey { return insightKey{w.Period, w.Start, w.End, lang} }

// insightVersion is a stored version.
type insightVersion struct {
	Version      int
	Summary      string
	UsedAI       bool
	SourceKind   string
	ModelName    *string
	Snapshot     []byte
	ContextHash  string
	ConfigHash   string
	GeneratedBy  *string // user id
	GeneratedAt  time.Time
	IsCurrent    bool
	GeneratedFor *string // the generator's name, for the history
}

const versionCols = `version, summary, used_ai, source_kind, model_name, context_snapshot, context_hash, config_hash, generated_by_user_id, generated_at, current_slot IS NOT NULL`

func scanVersion(row pgx.Row) (*insightVersion, error) {
	var v insightVersion
	if err := row.Scan(&v.Version, &v.Summary, &v.UsedAI, &v.SourceKind, &v.ModelName, &v.Snapshot, &v.ContextHash, &v.ConfigHash, &v.GeneratedBy, &v.GeneratedAt, &v.IsCurrent); err != nil {
		return nil, err
	}
	v.GeneratedAt = v.GeneratedAt.UTC()
	return &v, nil
}

// currentInsight is the newest version of the period, nil when there is none.
func (r *Repository) currentInsight(ctx context.Context, k insightKey) (*insightVersion, error) {
	v, err := scanVersion(r.pool.QueryRow(ctx, `SELECT `+versionCols+` FROM recruit_report_insights
		WHERE period = $1 AND start_date = $2 AND end_date = $3 AND lang = $4 AND current_slot = 1`, k.Period, k.Start, k.End, k.Lang))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("current insight: %w", err)
	}
	return v, nil
}

// insightHistory lists every version of the period, newest first, with the name of who generated it (null for the system).
func (r *Repository) insightHistory(ctx context.Context, k insightKey) ([]insightVersion, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT i.version, i.summary, i.used_ai, i.source_kind, i.model_name, i.context_snapshot, i.context_hash, i.config_hash,
		       i.generated_by_user_id, i.generated_at, i.current_slot IS NOT NULL, u.name
		FROM recruit_report_insights i LEFT JOIN users u ON u.id = i.generated_by_user_id
		WHERE i.period = $1 AND i.start_date = $2 AND i.end_date = $3 AND i.lang = $4 ORDER BY i.version DESC`, k.Period, k.Start, k.End, k.Lang)
	if err != nil {
		return nil, fmt.Errorf("insight history: %w", err)
	}
	defer rows.Close()
	out := []insightVersion{}
	for rows.Next() {
		var v insightVersion
		if err := rows.Scan(&v.Version, &v.Summary, &v.UsedAI, &v.SourceKind, &v.ModelName, &v.Snapshot, &v.ContextHash, &v.ConfigHash,
			&v.GeneratedBy, &v.GeneratedAt, &v.IsCurrent, &v.GeneratedFor); err != nil {
			return nil, err
		}
		v.GeneratedAt = v.GeneratedAt.UTC()
		out = append(out, v)
	}
	return out, rows.Err()
}

// acquireLease takes the period's lease: it is made when there is none and taken over when the one there is has
// expired; it returns "" when somebody else holds a live one. One statement, so two requests cannot both win.
func (r *Repository) acquireLease(ctx context.Context, k insightKey, reason string) (string, error) {
	token, err := newLeaseToken()
	if err != nil {
		return "", err
	}
	var got string
	err = r.pool.QueryRow(ctx, `
		INSERT INTO recruit_report_insight_locks (period, start_date, end_date, lang, owner_token, reason, expires_at, updated_at)
		VALUES ($1, $2, $3, $7, $4, $5, now() + make_interval(secs => $6), now())
		ON CONFLICT (period, start_date, end_date, lang) DO UPDATE
		   SET owner_token = EXCLUDED.owner_token, reason = EXCLUDED.reason, expires_at = EXCLUDED.expires_at, updated_at = now()
		 WHERE recruit_report_insight_locks.expires_at <= now()
		RETURNING owner_token`, k.Period, k.Start, k.End, token, reason, leaseTTLSeconds, k.Lang).Scan(&got)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("acquire insight lease: %w", err)
	}
	return got, nil
}

// releaseLease gives the lease back; it is idempotent and only ever deletes the lease of this token (a lease
// somebody else took over is theirs). It runs after the request may have been cancelled, so it has a context of
// its own.
func (r *Repository) releaseLease(ctx context.Context, k insightKey, token string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err := r.pool.Exec(ctx, `DELETE FROM recruit_report_insight_locks WHERE period = $1 AND start_date = $2 AND end_date = $3 AND lang = $5 AND owner_token = $4`,
		k.Period, k.Start, k.End, token, k.Lang)
	return err
}

// newInsightVersion is what is saved.
type newInsightVersion struct {
	Summary     string
	UsedAI      bool
	SourceKind  string // 'ai' or 'local_fallback'
	ModelName   string
	Snapshot    []byte
	ContextHash string
	ConfigHash  string
	By          string
}

// saveInsight makes the new current version in one transaction: it locks the lease and checks it is still this
// token's and live, demotes the old current version, inserts the next version number as the current one and deletes
// the lease. Without the lease it saves nothing and returns ErrLeaseLost.
func (r *Repository) saveInsight(ctx context.Context, k insightKey, token string, n newInsightVersion) (*insightVersion, error) {
	ctx = context.WithoutCancel(ctx) // a client that went away does not make the save half
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin save insight: %w", err)
	}
	defer tx.Rollback(ctx)

	var owner string
	var live bool
	err = tx.QueryRow(ctx, `SELECT owner_token, expires_at > now() FROM recruit_report_insight_locks
		WHERE period = $1 AND start_date = $2 AND end_date = $3 AND lang = $4 FOR UPDATE`, k.Period, k.Start, k.End, k.Lang).Scan(&owner, &live)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (owner != token || !live)) {
		return nil, ErrLeaseLost
	}
	if err != nil {
		return nil, fmt.Errorf("lock insight lease: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE recruit_report_insights SET current_slot = NULL
		WHERE period = $1 AND start_date = $2 AND end_date = $3 AND lang = $4 AND current_slot = 1`, k.Period, k.Start, k.End, k.Lang); err != nil {
		return nil, fmt.Errorf("demote insight: %w", err)
	}
	var model, by any
	if n.ModelName != "" {
		model = n.ModelName
	}
	if n.By != "" {
		by = n.By
	}
	var generatedAt pgtype.Timestamptz
	var version int
	if err := tx.QueryRow(ctx, `
		INSERT INTO recruit_report_insights (period, start_date, end_date, lang, version, summary, used_ai, source_kind, model_name,
		                                     context_snapshot, context_hash, config_hash, generated_by_user_id, current_slot)
		VALUES ($1::varchar, $2::date, $3::date, $12::varchar,
		        (SELECT COALESCE(max(version), 0) + 1 FROM recruit_report_insights WHERE period = $1::varchar AND start_date = $2::date AND end_date = $3::date AND lang = $12::varchar),
		        $4, $5, $6, $7, $8, $9, $10, $11, 1)
		RETURNING version, generated_at`, k.Period, k.Start, k.End, n.Summary, n.UsedAI, n.SourceKind, model, n.Snapshot, n.ContextHash, n.ConfigHash, by, k.Lang).
		Scan(&version, &generatedAt); err != nil {
		return nil, fmt.Errorf("insert insight: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM recruit_report_insight_locks WHERE period = $1 AND start_date = $2 AND end_date = $3 AND lang = $4`, k.Period, k.Start, k.End, k.Lang); err != nil {
		return nil, fmt.Errorf("release insight lease: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit insight: %w", err)
	}
	v := &insightVersion{Version: version, Summary: n.Summary, UsedAI: n.UsedAI, SourceKind: n.SourceKind, Snapshot: n.Snapshot, ContextHash: n.ContextHash,
		ConfigHash: n.ConfigHash, GeneratedAt: generatedAt.Time.UTC(), IsCurrent: true}
	if n.ModelName != "" {
		v.ModelName = &n.ModelName
	}
	return v, nil
}

// newLeaseToken is a random token naming the owner of a lease (128 bits; the column holds 36 characters).
func newLeaseToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("lease token: %w", err)
	}
	return hex.EncodeToString(b), nil
}
