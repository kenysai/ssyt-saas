package employee

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	maxAttachmentBytes    = 10 << 20
	maxAttachmentsPerItem = 5
)

// disciplineCategories lists the categories each kind accepts (the table has the same check).
var disciplineCategories = map[string][]string{
	"reward":  {"commendation", "bonus", "honor"},
	"penalty": {"notice", "warning", "demerit", "fine", "other"},
}

var disciplineKindLabels = map[string]string{"reward": "奖励", "penalty": "处罚"}

// DisciplineRecord is one reward or penalty of an employee (employee_discipline_records).
type DisciplineRecord struct {
	ID              int       `json:"id"`
	EmployeeID      int       `json:"employee_id"`
	Kind            string    `json:"kind"` // reward | penalty
	Category        string    `json:"category"`
	Amount          *float64  `json:"amount"`
	OccurredOn      time.Time `json:"occurred_on"`
	Reason          string    `json:"reason"`
	CreatedBy       string    `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	AttachmentCount int       `json:"attachment_count"`
}

// DisciplineAttachment is the metadata of an attached file; the bytes are only read by the download.
type DisciplineAttachment struct {
	ID          int       `json:"id"`
	RecordID    int       `json:"record_id"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	Size        int       `json:"size"`
	UploadedBy  string    `json:"uploaded_by"`
	UploadedAt  time.Time `json:"uploaded_at"`
}

// CreateDisciplineRecordRequest is the request for POST /employees/:id/discipline-records.
type CreateDisciplineRecordRequest struct {
	Kind       string   `json:"kind" binding:"required"`
	Category   string   `json:"category" binding:"required"`
	Amount     *float64 `json:"amount" binding:"omitempty,gte=0,lt=100000000"`
	OccurredOn string   `json:"occurred_on" binding:"required"` // YYYY-MM-DD, not after today
	Reason     string   `json:"reason" binding:"required,max=2000"`
}

// attachmentTypes maps the accepted extensions to the content type that is stored and served.
var attachmentTypes = map[string]string{
	".pdf":  "application/pdf",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
}

// attachmentMagic are the first bytes each type must start with: the extension alone is not trusted.
var attachmentMagic = map[string][]byte{
	"application/pdf": []byte("%PDF-"),
	"image/png":       {0x89, 'P', 'N', 'G'},
	"image/jpeg":      {0xFF, 0xD8, 0xFF},
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": {'P', 'K', 0x03, 0x04},
}

// validateDisciplineInput checks kind, category and the date; it returns the parsed date.
func validateDisciplineInput(req *CreateDisciplineRecordRequest, now time.Time) (time.Time, error) {
	cats, ok := disciplineCategories[req.Kind]
	if !ok {
		return time.Time{}, ErrDisciplineKindInvalid
	}
	found := false
	for _, c := range cats {
		found = found || c == req.Category
	}
	if !found {
		return time.Time{}, ErrDisciplineCategoryInvalid
	}
	date, err := time.Parse("2006-01-02", req.OccurredOn)
	if err != nil || date.After(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)) {
		return time.Time{}, ErrDisciplineDateFuture
	}
	return date, nil
}

// checkAttachment validates a file by name, size and content, and returns the content type to store.
func checkAttachment(name string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", ErrAttachmentRequired
	}
	if len(data) > maxAttachmentBytes {
		return "", ErrAttachmentTooLarge
	}
	ct, ok := attachmentTypes[strings.ToLower(filepath.Ext(name))]
	if !ok || !bytes.HasPrefix(data, attachmentMagic[ct]) {
		return "", ErrAttachmentType
	}
	return ct, nil
}

// fitFileName shortens a name to the 255 characters of its column, keeping the extension.
func fitFileName(name string) string {
	const max = 255
	r := []rune(name)
	if len(r) <= max {
		return name
	}
	ext := []rune(filepath.Ext(name))
	if len(ext) >= max {
		ext = nil
	}
	return string(r[:max-len(ext)]) + string(ext)
}

// ---------------------------------------------------------------- repository

const disciplineColumns = `r.id, r.employee_id, r.kind, r.category, r.amount::float8, r.occurred_on, r.reason, r.created_by, r.created_at,
	(SELECT count(*) FROM employee_discipline_attachments a WHERE a.record_id = r.id)`

func scanDiscipline(row pgx.Row) (*DisciplineRecord, error) {
	d := &DisciplineRecord{}
	err := row.Scan(&d.ID, &d.EmployeeID, &d.Kind, &d.Category, &d.Amount, &d.OccurredOn, &d.Reason, &d.CreatedBy, &d.CreatedAt, &d.AttachmentCount)
	return d, err
}

func (r *Repository) ListDisciplineRecords(ctx context.Context, employeeID int) ([]*DisciplineRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+disciplineColumns+` FROM employee_discipline_records r
		WHERE r.employee_id = $1 ORDER BY r.occurred_on DESC, r.id DESC`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*DisciplineRecord, 0)
	for rows.Next() {
		d, err := scanDiscipline(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *Repository) InsertDisciplineRecord(ctx context.Context, d *DisciplineRecord) error {
	return r.pool.QueryRow(ctx, `INSERT INTO employee_discipline_records (employee_id, kind, category, amount, occurred_on, reason, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at`,
		d.EmployeeID, d.Kind, d.Category, d.Amount, d.OccurredOn, d.Reason, d.CreatedBy).Scan(&d.ID, &d.CreatedAt)
}

// DeleteDisciplineRecord removes a record of the employee (its attachments go with it); nil when there is none.
func (r *Repository) DeleteDisciplineRecord(ctx context.Context, employeeID, recordID int) (*DisciplineRecord, error) {
	var d DisciplineRecord
	err := r.pool.QueryRow(ctx, `DELETE FROM employee_discipline_records WHERE id = $1 AND employee_id = $2 RETURNING id, kind`,
		recordID, employeeID).Scan(&d.ID, &d.Kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &d, err
}

func (r *Repository) disciplineRecordExists(ctx context.Context, employeeID, recordID int) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employee_discipline_records WHERE id = $1 AND employee_id = $2)`, recordID, employeeID).Scan(&ok)
	return ok, err
}

func (r *Repository) ListDisciplineAttachments(ctx context.Context, recordID int) ([]*DisciplineAttachment, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, record_id, file_name, content_type, size, uploaded_by, uploaded_at
		FROM employee_discipline_attachments WHERE record_id = $1 ORDER BY id`, recordID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*DisciplineAttachment, 0)
	for rows.Next() {
		a := &DisciplineAttachment{}
		if err := rows.Scan(&a.ID, &a.RecordID, &a.FileName, &a.ContentType, &a.Size, &a.UploadedBy, &a.UploadedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// InsertDisciplineAttachment stores a file unless the record already has the maximum (checked in the statement, so
// two uploads at once cannot both slip under the limit: the record row is locked first).
func (r *Repository) InsertDisciplineAttachment(ctx context.Context, a *DisciplineAttachment, data []byte) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT 1 FROM employee_discipline_records WHERE id = $1 FOR UPDATE`, a.RecordID); err != nil {
		return err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM employee_discipline_attachments WHERE record_id = $1`, a.RecordID).Scan(&n); err != nil {
		return err
	}
	if n >= maxAttachmentsPerItem {
		return ErrAttachmentLimit
	}
	if err := tx.QueryRow(ctx, `INSERT INTO employee_discipline_attachments (record_id, file_name, content_type, size, data, uploaded_by)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id, uploaded_at`, a.RecordID, a.FileName, a.ContentType, len(data), data, a.UploadedBy).Scan(&a.ID, &a.UploadedAt); err != nil {
		return err
	}
	a.Size = len(data)
	return tx.Commit(ctx)
}

// GetDisciplineAttachment reads a file, only when its record belongs to the employee of the path.
func (r *Repository) GetDisciplineAttachment(ctx context.Context, employeeID, recordID, attachmentID int) (*DisciplineAttachment, []byte, error) {
	a := &DisciplineAttachment{}
	var data []byte
	err := r.pool.QueryRow(ctx, `SELECT a.id, a.record_id, a.file_name, a.content_type, a.size, a.uploaded_by, a.uploaded_at, a.data
		FROM employee_discipline_attachments a JOIN employee_discipline_records r ON r.id = a.record_id
		WHERE a.id = $1 AND a.record_id = $2 AND r.employee_id = $3`, attachmentID, recordID, employeeID).
		Scan(&a.ID, &a.RecordID, &a.FileName, &a.ContentType, &a.Size, &a.UploadedBy, &a.UploadedAt, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrAttachmentNotFound
	}
	return a, data, err
}

func (r *Repository) DeleteDisciplineAttachment(ctx context.Context, employeeID, recordID, attachmentID int) (string, error) {
	var name string
	err := r.pool.QueryRow(ctx, `DELETE FROM employee_discipline_attachments a USING employee_discipline_records r
		WHERE a.id = $1 AND a.record_id = $2 AND r.id = a.record_id AND r.employee_id = $3 RETURNING a.file_name`,
		attachmentID, recordID, employeeID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAttachmentNotFound
	}
	return name, err
}

// ---------------------------------------------------------------- service

func (s *Service) requireEmployee(ctx context.Context, employeeID int) error {
	emp, err := s.repo.GetByID(ctx, employeeID)
	if err != nil {
		return err
	}
	if emp == nil {
		return ErrEmployeeNotFound
	}
	return nil
}

func (s *Service) requireDisciplineRecord(ctx context.Context, employeeID, recordID int) error {
	ok, err := s.repo.disciplineRecordExists(ctx, employeeID, recordID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrDisciplineNotFound
	}
	return nil
}

func (s *Service) ListDisciplineRecords(ctx context.Context, employeeID int) ([]*DisciplineRecord, error) {
	if err := s.requireEmployee(ctx, employeeID); err != nil {
		return nil, err
	}
	return s.repo.ListDisciplineRecords(ctx, employeeID)
}

// CreateDisciplineRecord validates and adds a record. The audit row names the record, never the amount or the reason.
func (s *Service) CreateDisciplineRecord(ctx context.Context, employeeID int, req *CreateDisciplineRecordRequest, changedBy string) (*DisciplineRecord, error) {
	if err := s.requireEmployee(ctx, employeeID); err != nil {
		return nil, err
	}
	date, err := validateDisciplineInput(req, time.Now())
	if err != nil {
		return nil, err
	}
	d := &DisciplineRecord{EmployeeID: employeeID, Kind: req.Kind, Category: req.Category, Amount: req.Amount, OccurredOn: date, Reason: req.Reason, CreatedBy: changedBy}
	if err := s.repo.InsertDisciplineRecord(ctx, d); err != nil {
		return nil, err
	}
	s.logDiscipline(ctx, employeeID, changedBy, fmt.Sprintf("新增%s记录 #%d", disciplineKindLabels[d.Kind], d.ID))
	return d, nil
}

func (s *Service) DeleteDisciplineRecord(ctx context.Context, employeeID, recordID int, changedBy string) error {
	d, err := s.repo.DeleteDisciplineRecord(ctx, employeeID, recordID)
	if err != nil {
		return err
	}
	if d == nil {
		return ErrDisciplineNotFound
	}
	s.logDiscipline(ctx, employeeID, changedBy, fmt.Sprintf("删除%s记录 #%d", disciplineKindLabels[d.Kind], d.ID))
	return nil
}

func (s *Service) ListDisciplineAttachments(ctx context.Context, employeeID, recordID int) ([]*DisciplineAttachment, error) {
	if err := s.requireDisciplineRecord(ctx, employeeID, recordID); err != nil {
		return nil, err
	}
	return s.repo.ListDisciplineAttachments(ctx, recordID)
}

func (s *Service) AddDisciplineAttachment(ctx context.Context, employeeID, recordID int, name string, data []byte, changedBy string) (*DisciplineAttachment, error) {
	if err := s.requireDisciplineRecord(ctx, employeeID, recordID); err != nil {
		return nil, err
	}
	ct, err := checkAttachment(name, data)
	if err != nil {
		return nil, err
	}
	a := &DisciplineAttachment{RecordID: recordID, FileName: fitFileName(filepath.Base(name)), ContentType: ct, UploadedBy: changedBy}
	if err := s.repo.InsertDisciplineAttachment(ctx, a, data); err != nil {
		return nil, err
	}
	s.logDiscipline(ctx, employeeID, changedBy, fmt.Sprintf("为记录 #%d 上传附件 #%d", recordID, a.ID))
	return a, nil
}

func (s *Service) GetDisciplineAttachment(ctx context.Context, employeeID, recordID, attachmentID int) (*DisciplineAttachment, []byte, error) {
	return s.repo.GetDisciplineAttachment(ctx, employeeID, recordID, attachmentID)
}

func (s *Service) DeleteDisciplineAttachment(ctx context.Context, employeeID, recordID, attachmentID int, changedBy string) error {
	if _, err := s.repo.DeleteDisciplineAttachment(ctx, employeeID, recordID, attachmentID); err != nil {
		return err
	}
	s.logDiscipline(ctx, employeeID, changedBy, fmt.Sprintf("删除记录 #%d 的附件 #%d", recordID, attachmentID))
	return nil
}

func (s *Service) logDiscipline(ctx context.Context, employeeID int, changedBy, remark string) {
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: employeeID, Action: "update", FieldName: "discipline_record", ChangedBy: changedBy, ChangedAt: time.Now(), Remark: remark,
	})
}
