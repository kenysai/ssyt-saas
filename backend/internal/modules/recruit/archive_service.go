package recruit

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

const (
	// DefaultArchiveRetentionDays is how long an imported batch is kept when the importer does not say: three years.
	// Personal data is not kept for good by default; "for good" is asked for (retention_days = 0).
	DefaultArchiveRetentionDays = 3 * 365
	// MaxArchiveRetentionDays is the longest retention that can be set (ten years).
	MaxArchiveRetentionDays = 3650
	// ArchiveKeepForGood, as retention_days of an import, keeps the batch until somebody deletes it.
	ArchiveKeepForGood = 0
)

// ArchiveService is the business of the historical resume library: importing a file as a batch, who sees what of
// it, retention, and deleting a batch. Like the repository's SQL it knows no owner scope: the rows belong to no
// candidate; access is by permission (archive_routes.go).
type ArchiveService struct {
	repo *Repository
	log  *zap.Logger
}

// NewArchiveService creates the service on the recruitment repository.
func NewArchiveService(repo *Repository, log *zap.Logger) *ArchiveService {
	if log == nil {
		log = zap.NewNop()
	}
	return &ArchiveService{repo: repo, log: log}
}

// ArchiveImportResult is the answer of an import.
type ArchiveImportResult struct {
	BatchID        string             `json:"batch_id"`
	Filename       string             `json:"filename"`
	Imported       int                `json:"imported"`
	SkippedNoPhone int                `json:"skipped_no_phone"`
	TruncatedCells int                `json:"truncated_cells"`
	Headers        []string           `json:"headers"`
	Sheets         []ArchiveSheetStat `json:"sheets"`
	ExpiresAt      *time.Time         `json:"expires_at"`
	// PurgedBatches is how many expired batches this import cleared first
	PurgedBatches int `json:"purged_batches"`
}

// ArchiveKind says what kind of file a name is by its extension ("" for neither .xlsx nor .csv).
func ArchiveKind(filename string) string {
	switch strings.ToLower(path.Ext(strings.ReplaceAll(filename, `\`, "/"))) {
	case ".xlsx":
		return "xlsx"
	case ".csv":
		return "csv"
	}
	return ""
}

// CheckRetentionDays validates the retention an import or an edit asks for: nil = for good, else 1..3650.
func CheckRetentionDays(days *int) error {
	if days != nil && (*days < 1 || *days > MaxArchiveRetentionDays) {
		return ErrArchiveRetentionInvalid
	}
	return nil
}

// Import reads a file and stores it as one batch: the batch row and every record in a single transaction (a file
// that fails halfway leaves nothing), a file that was imported before is refused. retention is the number of days
// the batch is kept (nil = for good). The batch opens no column to the recruiters: its importer does that after
// reading the headers (Update).
func (s *ArchiveService) Import(ctx context.Context, actor Actor, filename string, data []byte, retention *int) (*ArchiveImportResult, error) {
	if len(data) == 0 {
		return nil, ErrArchiveFileRequired
	}
	if len(data) > ArchiveMaxFileBytes {
		return nil, &FileTooLargeError{MaxMB: ArchiveMaxFileBytes >> 20}
	}
	kind := ArchiveKind(filename)
	if kind == "" {
		return nil, ErrArchiveFileType
	}
	if err := CheckRetentionDays(retention); err != nil {
		return nil, err
	}

	// Batches whose retention is over go first: they are not looked at any more, and they must not keep a file
	// from being imported again.
	purged, _, err := s.repo.PurgeExpiredArchive(ctx, s.repo.pool)
	if err != nil {
		return nil, err
	}

	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	if id, err := s.repo.ArchiveBatchBySHA(ctx, s.repo.pool, sha); err != nil {
		return nil, err
	} else if id != "" {
		return nil, archiveDuplicateFile(id)
	}

	parsed, err := ParseArchive(kind, data)
	if err != nil {
		return nil, err
	}
	id, err := newBatchID()
	if err != nil {
		return nil, err
	}
	var expires *time.Time
	err = s.repo.InTx(ctx, func(tx pgx.Tx) error {
		var err error
		expires, err = s.repo.InsertArchiveBatch(ctx, tx, NewArchiveBatch{
			ID: id, Filename: resumetext.SanitizeFilename(filename), SHA256: sha, Kind: kind, Rows: len(parsed.Rows),
			Skipped: parsed.Skipped, Headers: parsed.Headers, ImportedBy: actor.ID, RetentionDays: retention,
		})
		if err != nil {
			return err
		}
		return s.repo.CopyArchiveRows(ctx, tx, id, parsed.Rows)
	})
	if errors.Is(err, errArchiveDuplicateSHA) {
		// somebody imported the same file between the check and the insert
		existing, lookupErr := s.repo.ArchiveBatchBySHA(ctx, s.repo.pool, sha)
		if lookupErr != nil || existing == "" {
			return nil, fmt.Errorf("archive duplicate: %w", err)
		}
		return nil, archiveDuplicateFile(existing)
	}
	if err != nil {
		return nil, err
	}
	return &ArchiveImportResult{
		BatchID: id, Filename: resumetext.SanitizeFilename(filename), Imported: len(parsed.Rows), SkippedNoPhone: parsed.Skipped,
		TruncatedCells: parsed.Truncated, Headers: parsed.Headers, Sheets: parsed.Sheets, ExpiresAt: expires, PurgedBatches: purged,
	}, nil
}

// batchIDAlphabet is letters only: the audit trail masks every run of seven or more digits (phone numbers), which
// would garble an identifier that happens to hold one.
const batchIDAlphabet = "abcdefghijklmnopqrstuvwxyz"

// newBatchID is 32 random letters (the width of the column, about 150 bits).
func newBatchID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("batch id: %w", err)
	}
	for i, v := range b {
		b[i] = batchIDAlphabet[int(v)%len(batchIDAlphabet)] // the modulo bias of 256 mod 26 is of no matter for an identifier
	}
	return string(b), nil
}

// ArchiveBatchEdit is the body of PUT /resume-archive/batches/:id: what was sent changes, what was not stays.
// retention_days null keeps the batch for good.
type ArchiveBatchEdit struct {
	PublicFields  Opt[[]string] `json:"public_fields"`
	RetentionDays Opt[int]      `json:"retention_days"`
}

// Update changes the public columns and the retention of a batch. A public column must be one of the headers of
// the batch's file; the list is cleaned of blanks and repeats. The retention counts from now. A batch whose retention
// is over cannot be changed (only deleted).
func (s *ArchiveService) Update(ctx context.Context, id string, req *ArchiveBatchEdit) (*ArchiveBatch, error) {
	if req.RetentionDays.Set {
		if err := CheckRetentionDays(req.RetentionDays.Value); err != nil {
			return nil, err
		}
	}
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		b, err := s.repo.LockArchiveBatch(ctx, tx, id)
		if err != nil {
			return err
		}
		if b.Expired {
			return ErrArchiveBatchExpired // a new retention would make its records readable again
		}
		var public []string
		if req.PublicFields.Set {
			known := map[string]bool{ArchiveSheetField: true}
			for _, h := range b.Headers {
				known[h] = true
			}
			seen := map[string]bool{}
			for _, f := range req.PublicFields.Or(nil) {
				if !known[f] {
					return archiveFieldUnknown(f)
				}
				if !seen[f] {
					seen[f] = true
					public = append(public, f)
				}
			}
		}
		return s.repo.UpdateArchiveBatch(ctx, tx, id, public, req.PublicFields.Set, req.RetentionDays.Set, req.RetentionDays.Value)
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetArchiveBatch(ctx, s.repo.pool, id)
}

// DeleteBatch deletes a batch and all its records for good and says how many records went.
func (s *ArchiveService) DeleteBatch(ctx context.Context, id string) (*ArchiveBatch, int, error) {
	var batch *ArchiveBatch
	var rows int
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		var err error
		if batch, err = s.repo.LockArchiveBatch(ctx, tx, id); err != nil {
			return err
		}
		rows, err = s.repo.DeleteArchiveBatch(ctx, tx, id)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return batch, rows, nil
}

// PurgeExpired deletes the batches whose retention is over.
func (s *ArchiveService) PurgeExpired(ctx context.Context) (batches, rows int, err error) {
	return s.repo.PurgeExpiredArchive(ctx, s.repo.pool)
}

// ArchiveStats is the overview of the library.
type ArchiveStats struct {
	Total   int                 `json:"total"` // records readable now (batches that have not expired)
	BySheet []ArchiveSheetCount `json:"by_sheet"`
	Batches []ArchiveBatch      `json:"batches"`
}

// Stats counts the library and lists its batches, the expired ones too (they wait to be cleared).
func (s *ArchiveService) Stats(ctx context.Context) (*ArchiveStats, error) {
	sheets, err := s.repo.ArchiveSheetCounts(ctx)
	if err != nil {
		return nil, err
	}
	batches, err := s.repo.ArchiveBatches(ctx)
	if err != nil {
		return nil, err
	}
	st := &ArchiveStats{BySheet: sheets, Batches: batches}
	for _, c := range sheets {
		st.Total += c.Count
	}
	return st, nil
}

// maxArchiveListPage is the largest page of the browse list.
const maxArchiveListPage = 200

// defaultArchiveListPage is the page size when none is asked for.
const defaultArchiveListPage = 50

// List browses the records of the batches that have not expired.
func (s *ArchiveService) List(ctx context.Context, f *ArchiveFilter) (*Page[ArchiveItem], error) {
	f.Query = strings.TrimSpace(f.Query)
	if err := checkPage(f.Page); err != nil {
		return nil, err
	}
	if f.PageSize < 1 {
		f.PageSize = defaultArchiveListPage
	}
	f.PageSize = clampPageSize(f.PageSize, maxArchiveListPage)
	return s.repo.ListArchive(ctx, f)
}
