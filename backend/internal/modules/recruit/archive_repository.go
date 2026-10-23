package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// The SQL of the historical resume library. None of it takes the recruitment owner scope: the rows belong to no
// candidate and no recruiter; who may touch them is a matter of permission (archive_routes.go). Every read leaves
// out the batches that have expired.

const constraintArchiveSHA = "uq_archive_batches_sha"

// notExpired is the condition on a batch alias that keeps the batches still within their retention.
func notExpired(alias string) string {
	return "(" + alias + ".expires_at IS NULL OR " + alias + ".expires_at > now())"
}

// ArchiveBatch is one import.
type ArchiveBatch struct {
	ID               string     `json:"batch_id"`
	Filename         string     `json:"filename"`
	SourceKind       string     `json:"source_kind"`
	RowCount         int        `json:"row_count"`
	SkippedNoPhone   int        `json:"skipped_no_phone"`
	Headers          []string   `json:"headers"`
	PublicFields     []string   `json:"public_fields"`
	ImportedByUserID *string    `json:"imported_by_user_id"`
	ImportedByName   *string    `json:"imported_by_name"`
	ImportedAt       time.Time  `json:"imported_at"`
	ExpiresAt        *time.Time `json:"expires_at"`
	Expired          bool       `json:"expired"`
}

const archiveBatchColumns = `b.id, b.filename, b.source_kind, b.row_count, b.skipped_no_phone, b.headers, b.public_fields,
	b.imported_by_user_id, u.name, b.imported_at, b.expires_at, (b.expires_at IS NOT NULL AND b.expires_at <= now())`

const archiveBatchFrom = ` FROM resume_archive_batches b LEFT JOIN users u ON u.id = b.imported_by_user_id`

func scanArchiveBatch(row pgx.Row) (*ArchiveBatch, error) {
	var b ArchiveBatch
	if err := row.Scan(&b.ID, &b.Filename, &b.SourceKind, &b.RowCount, &b.SkippedNoPhone, &b.Headers, &b.PublicFields,
		&b.ImportedByUserID, &b.ImportedByName, &b.ImportedAt, &b.ExpiresAt, &b.Expired); err != nil {
		return nil, err
	}
	if b.Headers == nil {
		b.Headers = []string{}
	}
	if b.PublicFields == nil {
		b.PublicFields = []string{}
	}
	return &b, nil
}

// GetArchiveBatch reads one batch, expired or not.
func (r *Repository) GetArchiveBatch(ctx context.Context, q Querier, id string) (*ArchiveBatch, error) {
	b, err := scanArchiveBatch(q.QueryRow(ctx, `SELECT `+archiveBatchColumns+archiveBatchFrom+` WHERE b.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrArchiveBatchNotFound
	}
	return b, err
}

// ArchiveBatchBySHA finds the batch a file was imported as ("" when it was not).
func (r *Repository) ArchiveBatchBySHA(ctx context.Context, q Querier, sha string) (string, error) {
	var id string
	err := q.QueryRow(ctx, `SELECT id FROM resume_archive_batches WHERE file_sha256 = $1`, sha).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// NewArchiveBatch is a batch about to be written.
type NewArchiveBatch struct {
	ID, Filename, SHA256, Kind string
	Rows, Skipped              int
	Headers                    []string
	ImportedBy                 string
	RetentionDays              *int
}

// InsertArchiveBatch writes the batch row of an import and returns when it expires (nil = kept for good). A file
// that was imported before is errArchiveDuplicateSHA.
func (r *Repository) InsertArchiveBatch(ctx context.Context, tx pgx.Tx, b NewArchiveBatch) (*time.Time, error) {
	var expires *time.Time
	err := tx.QueryRow(ctx, `
		INSERT INTO resume_archive_batches (id, filename, file_sha256, source_kind, row_count, skipped_no_phone, headers, imported_by_user_id, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8::text, ''), CASE WHEN $9::int IS NULL THEN NULL ELSE now() + make_interval(days => $9::int) END)
		RETURNING expires_at`,
		b.ID, b.Filename, b.SHA256, b.Kind, b.Rows, b.Skipped, b.Headers, b.ImportedBy, b.RetentionDays).Scan(&expires)
	if isUniqueViolation(err, constraintArchiveSHA) {
		return nil, errArchiveDuplicateSHA
	}
	if err != nil {
		return nil, fmt.Errorf("insert archive batch: %w", err)
	}
	return expires, nil
}

// errArchiveDuplicateSHA is internal: the file's hash is the hash of a batch that exists.
var errArchiveDuplicateSHA = errors.New("archive file already imported")

// CopyArchiveRows writes the rows of a batch in one COPY (inside the transaction of the batch row).
func (r *Repository) CopyArchiveRows(ctx context.Context, tx pgx.Tx, batchID string, rows []ArchiveRow) error {
	src := make([][]any, len(rows))
	for i, row := range rows {
		data, err := json.Marshal(row.Data)
		if err != nil {
			return fmt.Errorf("encode archive row: %w", err)
		}
		src[i] = []any{row.PhoneNorm, row.PhoneRaw, row.Name, row.Sheet, data, batchID}
	}
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"resume_archive"},
		[]string{"phone_norm", "phone_raw", "name", "source_sheet", "data", "import_batch"}, pgx.CopyFromRows(src))
	if err != nil {
		return fmt.Errorf("copy archive rows: %w", err)
	}
	return nil
}

// PurgeExpiredArchive deletes the batches whose retention is over, with their rows (ON DELETE CASCADE), for good.
func (r *Repository) PurgeExpiredArchive(ctx context.Context, q Querier) (batches, rows int, err error) {
	err = q.QueryRow(ctx, `
		WITH gone AS (DELETE FROM resume_archive_batches WHERE expires_at IS NOT NULL AND expires_at <= now() RETURNING row_count)
		SELECT count(*), COALESCE(sum(row_count), 0) FROM gone`).Scan(&batches, &rows)
	if err != nil {
		return 0, 0, fmt.Errorf("purge expired archive: %w", err)
	}
	return batches, rows, nil
}

// LockArchiveBatch takes a batch FOR UPDATE and returns it.
func (r *Repository) LockArchiveBatch(ctx context.Context, tx pgx.Tx, id string) (*ArchiveBatch, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM resume_archive_batches WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, fmt.Errorf("lock archive batch: %w", err)
	}
	return r.GetArchiveBatch(ctx, tx, id)
}

// UpdateArchiveBatch writes the public columns (when public is not nil) and the retention (when setRetention:
// days nil = kept for good, else it ends that many days from now).
func (r *Repository) UpdateArchiveBatch(ctx context.Context, tx pgx.Tx, id string, public []string, setPublic, setRetention bool, days *int) error {
	if setPublic {
		if public == nil {
			public = []string{}
		}
		if _, err := tx.Exec(ctx, `UPDATE resume_archive_batches SET public_fields = $2 WHERE id = $1`, id, public); err != nil {
			return fmt.Errorf("update public fields: %w", err)
		}
	}
	if setRetention {
		if _, err := tx.Exec(ctx, `UPDATE resume_archive_batches SET expires_at = CASE WHEN $2::int IS NULL THEN NULL ELSE now() + make_interval(days => $2::int) END WHERE id = $1`, id, days); err != nil {
			return fmt.Errorf("update retention: %w", err)
		}
	}
	return nil
}

// DeleteArchiveBatch deletes a batch and its rows for good and returns how many rows went.
func (r *Repository) DeleteArchiveBatch(ctx context.Context, tx pgx.Tx, id string) (int, error) {
	var rows int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM resume_archive WHERE import_batch = $1`, id).Scan(&rows); err != nil {
		return 0, fmt.Errorf("count archive rows: %w", err)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM resume_archive_batches WHERE id = $1`, id)
	if err != nil {
		return 0, fmt.Errorf("delete archive batch: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return 0, ErrArchiveBatchNotFound
	}
	return rows, nil
}

// ---------------------------------------------------------------- browsing

// ArchiveItem is a row of the library as the people who may read it see it: the whole of it.
type ArchiveItem struct {
	ID          int             `json:"id"`
	Name        *string         `json:"name"`
	PhoneRaw    *string         `json:"phone_raw"`
	SourceSheet *string         `json:"source_sheet"`
	Data        json.RawMessage `json:"data"`
	BatchID     string          `json:"batch_id"`
	CreatedAt   time.Time       `json:"created_at"`
}

// ArchiveFilter is the query of the browse list.
type ArchiveFilter struct {
	Query       string // a mobile number: that number; otherwise a name or part of it
	BatchID     string
	SourceSheet string
	Page        int
	PageSize    int
}

// ListArchive pages through the rows of the batches that have not expired, newest first.
func (r *Repository) ListArchive(ctx context.Context, f *ArchiveFilter) (*Page[ArchiveItem], error) {
	var a sqlArgs
	conds := []string{notExpired("b")}
	if f.Query != "" {
		if norm := NormalizePhone(f.Query); isMobile(norm) {
			conds = append(conds, "a.phone_norm = "+a.Add(norm))
		} else {
			conds = append(conds, "a.name ILIKE "+a.Add(likePattern(f.Query)))
		}
	}
	if f.BatchID != "" {
		conds = append(conds, "a.import_batch = "+a.Add(f.BatchID))
	}
	if f.SourceSheet != "" {
		conds = append(conds, "a.source_sheet = "+a.Add(f.SourceSheet))
	}
	w := where(conds...)
	const from = ` FROM resume_archive a JOIN resume_archive_batches b ON b.id = a.import_batch`

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*)`+from+w, a.vals...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count archive: %w", err)
	}
	limit, offset := a.Add(f.PageSize), a.Add((f.Page-1)*f.PageSize)
	rows, err := r.pool.Query(ctx, `SELECT a.id, a.name, a.phone_raw, a.source_sheet, a.data, a.import_batch, a.created_at`+from+w+
		` ORDER BY a.id DESC LIMIT `+limit+` OFFSET `+offset, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("list archive: %w", err)
	}
	defer rows.Close()
	items := []ArchiveItem{}
	for rows.Next() {
		var it ArchiveItem
		if err := rows.Scan(&it.ID, &it.Name, &it.PhoneRaw, &it.SourceSheet, &it.Data, &it.BatchID, &it.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &Page[ArchiveItem]{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// ArchiveSheetCount is how many rows a source sheet has.
type ArchiveSheetCount struct {
	SourceSheet string `json:"source_sheet"`
	Count       int    `json:"count"`
}

// ArchiveSheetCounts counts the rows of the batches that have not expired by sheet.
func (r *Repository) ArchiveSheetCounts(ctx context.Context) ([]ArchiveSheetCount, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT COALESCE(a.source_sheet, ''), count(*) FROM resume_archive a JOIN resume_archive_batches b ON b.id = a.import_batch
		WHERE `+notExpired("b")+` GROUP BY 1 ORDER BY 2 DESC, 1`)
	if err != nil {
		return nil, fmt.Errorf("archive sheets: %w", err)
	}
	defer rows.Close()
	out := []ArchiveSheetCount{}
	for rows.Next() {
		var c ArchiveSheetCount
		if err := rows.Scan(&c.SourceSheet, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ArchiveBatches lists every batch, the expired ones too (so that they can be cleared), newest first.
func (r *Repository) ArchiveBatches(ctx context.Context) ([]ArchiveBatch, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+archiveBatchColumns+archiveBatchFrom+` ORDER BY b.imported_at DESC, b.id`)
	if err != nil {
		return nil, fmt.Errorf("archive batches: %w", err)
	}
	defer rows.Close()
	out := []ArchiveBatch{}
	for rows.Next() {
		b, err := scanArchiveBatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}
