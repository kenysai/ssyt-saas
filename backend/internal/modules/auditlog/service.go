package auditlog

import (
	"context"
	"encoding/base64"
	"encoding/csv"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/audit"
)

// StatsProvider is the recorder's counters (nil when auditing is off).
type StatsProvider interface {
	Stats() audit.Counters
}

// Settings are the effective audit settings shown by the status endpoint.
type Settings struct {
	Enabled       bool
	LogReads      bool
	RetentionDays int
}

type Service struct {
	repo     *Repository
	stats    StatsProvider
	settings Settings
	now      func() time.Time
}

func NewService(repo *Repository, stats StatsProvider, settings Settings) *Service {
	return &Service{repo: repo, stats: stats, settings: settings, now: time.Now}
}

type cursor struct {
	at time.Time
	id int64
}

func encodeCursor(c cursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.at.UnixMicro(), 10) + "|" + strconv.FormatInt(c.id, 10)))
}

func decodeCursor(s string) (*cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("%w: cursor", ErrInvalidParam)
	}
	us, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return nil, fmt.Errorf("%w: cursor", ErrInvalidParam)
	}
	u, err1 := strconv.ParseInt(us, 10, 64)
	i, err2 := strconv.ParseInt(id, 10, 64)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("%w: cursor", ErrInvalidParam)
	}
	return &cursor{at: time.UnixMicro(u).UTC(), id: i}, nil
}

var (
	categories = map[string]bool{"auth": true, "security": true, "write": true, "export": true, "read": true}
	outcomes   = map[string]bool{"success": true, "failure": true, "denied": true, "error": true}
)

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidParam, fmt.Sprintf(format, args...))
}

// ParseFilter validates the query parameters. A query always has a time range (default: the last 7 days,
// at most 92 days) so that it only touches a few monthly partitions.
func (s *Service) ParseFilter(raw RawFilter) (*Filter, error) {
	f := &Filter{PageSize: DefaultPageSize}
	now := s.now().UTC()
	var err error
	f.To = now
	if raw.To != "" {
		if f.To, err = time.Parse(time.RFC3339, raw.To); err != nil {
			return nil, bad("to must be RFC3339")
		}
	}
	f.From = f.To.Add(-DefaultRange)
	if raw.From != "" {
		if f.From, err = time.Parse(time.RFC3339, raw.From); err != nil {
			return nil, bad("from must be RFC3339")
		}
	}
	f.From, f.To = f.From.UTC(), f.To.UTC()
	if f.From.After(f.To) {
		return nil, bad("from must not be after to")
	}
	if f.To.Sub(f.From) > MaxRange {
		return nil, bad("the time range must not exceed 92 days")
	}
	if raw.PageSize != "" {
		n, err := strconv.Atoi(raw.PageSize)
		if err != nil || n < 1 || n > MaxPageSize {
			return nil, bad("page_size must be between 1 and %d", MaxPageSize)
		}
		f.PageSize = n
	}
	if raw.Category != "" && !categories[raw.Category] {
		return nil, bad("unknown category")
	}
	if raw.Outcome != "" && !outcomes[raw.Outcome] {
		return nil, bad("unknown outcome")
	}
	if raw.IP != "" {
		a, err := netip.ParseAddr(strings.TrimSpace(raw.IP))
		if err != nil {
			return nil, bad("ip is not an IP address")
		}
		f.IP = a.String()
	}
	for _, p := range []struct {
		name string
		v    string
		dst  *string
	}{{"user", raw.User, &f.User}, {"action", raw.Action, &f.Action}, {"resource", raw.Resource, &f.Resource}, {"q", raw.Q, &f.Q}} {
		v := strings.TrimSpace(p.v)
		if len([]rune(v)) > 100 {
			return nil, bad("%s is too long", p.name)
		}
		*p.dst = v
	}
	f.Category, f.Outcome = raw.Category, raw.Outcome
	if raw.Cursor != "" {
		if f.After, err = decodeCursor(raw.Cursor); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// List returns one page, newest first.
func (s *Service) List(ctx context.Context, raw RawFilter) (*ListResult, error) {
	f, err := s.ParseFilter(raw)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.List(ctx, f, f.PageSize+1)
	if err != nil {
		return nil, err
	}
	res := &ListResult{Items: rows}
	if len(rows) > f.PageSize {
		res.Items = rows[:f.PageSize]
		res.HasMore = true
		last := res.Items[len(res.Items)-1]
		res.NextCursor = encodeCursor(cursor{at: last.OccurredAt, id: last.ID})
	}
	if res.Items == nil {
		res.Items = []Row{}
	}
	return res, nil
}

// Get returns one event. occurredAt (optional) narrows the search to one partition.
func (s *Service) Get(ctx context.Context, idStr, occurredAt string) (*Event, error) {
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id < 1 {
		return nil, bad("invalid id")
	}
	var at *time.Time
	if occurredAt != "" {
		t, err := time.Parse(time.RFC3339Nano, occurredAt)
		if err != nil {
			return nil, bad("occurred_at must be RFC3339")
		}
		at = &t
	}
	return s.repo.Get(ctx, id, at)
}

// Status reports the recorder and the stored range.
func (s *Service) Status(ctx context.Context) (*Status, error) {
	st := &Status{Enabled: s.settings.Enabled, LogReads: s.settings.LogReads, RetentionDays: s.settings.RetentionDays}
	if s.stats != nil {
		st.Counters = s.stats.Stats()
		st.QueueDepth = st.Counters.QueueDepth
	}
	oldest, err := s.repo.Oldest(ctx)
	if err != nil {
		return nil, err
	}
	st.OldestEventAt = oldest
	return st, nil
}

var csvHeader = []string{"id", "occurred_at", "category", "action", "outcome", "user_id", "user_name", "ip", "method", "route",
	"resource", "resource_id", "status", "duration_ms", "repeat_count", "summary", "path", "query", "request_id"}

// ExportPlan validates the filter and says whether the export will be cut at MaxExportRows (the HTTP header has to
// be sent before the body).
func (s *Service) ExportPlan(ctx context.Context, raw RawFilter) (*Filter, bool, error) {
	f, err := s.ParseFilter(raw)
	if err != nil {
		return nil, false, err
	}
	f.After = nil
	n, err := s.repo.CountUpTo(ctx, f, MaxExportRows+1)
	if err != nil {
		return nil, false, err
	}
	return f, n > MaxExportRows, nil
}

// WriteCSV streams the filtered events (newest first, at most MaxExportRows) as CSV with a UTF-8 BOM, one page of
// the table at a time. It returns how many rows were written.
func (s *Service) WriteCSV(ctx context.Context, w io.Writer, f *Filter) (int, error) {
	if _, err := w.Write([]byte("\xEF\xBB\xBF")); err != nil {
		return 0, err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return 0, err
	}
	page := *f
	page.After = nil
	total := 0
	for total < MaxExportRows {
		limit := min(exportPage, MaxExportRows-total)
		rows, err := s.repo.List(ctx, &page, limit)
		if err != nil {
			return total, err
		}
		for _, r := range rows {
			if err := cw.Write(csvRecord(r)); err != nil {
				return total, err
			}
		}
		total += len(rows)
		cw.Flush()
		if err := cw.Error(); err != nil {
			return total, err
		}
		if len(rows) < limit {
			break
		}
		last := rows[len(rows)-1]
		page.After = &cursor{at: last.OccurredAt, id: last.ID}
	}
	return total, nil
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// safeCell stops a spreadsheet from treating text written by a user (a search keyword, a user agent) as a formula.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func csvRecord(r Row) []string {
	return []string{
		strconv.FormatInt(r.ID, 10), r.OccurredAt.UTC().Format(time.RFC3339Nano), r.Category, r.Action, r.Outcome,
		safeCell(str(r.UserID)), safeCell(str(r.UserName)), str(r.IP), r.Method, r.Route, r.Resource, safeCell(str(r.ResourceID)),
		strconv.Itoa(r.Status), strconv.Itoa(r.DurationMS), strconv.Itoa(r.RepeatCount), safeCell(str(r.Summary)),
		safeCell(r.Path), safeCell(r.Query), str(r.RequestID),
	}
}
