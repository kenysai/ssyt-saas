//go:build integration

package apitest

import (
	"errors"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/jackc/pgx/v5/pgconn"
)

// Migration 000180: what the written_exams table refuses on its own, whatever the code above it does.
func TestRecruitExamConstraints(t *testing.T) {
	env := testutil.New(t)
	cid := env.Candidate(t, "Schema", 0, "t-rec-a")
	hash := "decode(repeat('ab', 32), 'hex')" // 32 bytes
	insert := func(cols, vals string) error {
		_, err := env.Pool.Exec(t.Context(), `INSERT INTO written_exams (candidate_id, questions, created_by_user_id`+cols+`)
			VALUES ($1, '{}', 'u'`+vals+`)`, cid)
		return err
	}

	// what must be accepted
	if err := insert("", ""); err != nil {
		t.Fatalf("a plain draft (questions '{}') must be accepted: %v", err)
	}
	sent := ", status, access_token_hash, token_expiry, sent_at"
	sentVals := ", 'sent', " + hash + ", now() + interval '7 days', now()"
	if err := insert(sent, sentVals); err != nil {
		t.Fatalf("a sent exam with a 32-byte hash and an expiry must be accepted: %v", err)
	}
	if err := insert(", status, access_token_hash, token_expiry, sent_at, started_at, deadline_at",
		", 'sent', decode(repeat('cd', 32), 'hex'), now() + interval '7 days', now(), now(), now() + interval '1 hour'"); err != nil {
		t.Fatalf("an exam in progress must be accepted: %v", err)
	}

	cases := []struct {
		name, constraint, cols, vals string
	}{
		{"questions that is not an object", "chk_exams_questions_obj", "", ""},
		{"answers that is not an object", "chk_exams_answers_obj", ", answers", ", '[]'"},
		{"answers over 256 KB", "chk_exams_answers_obj", ", answers", ", jsonb_build_object('1', repeat('x', 262200))"},
		{"a 16-byte hash", "chk_exams_hash_len", ", status, access_token_hash, token_expiry, sent_at",
			", 'sent', decode(repeat('ab', 16), 'hex'), now(), now()"},
		{"a hash without an expiry", "chk_exams_token_pair", ", status, access_token_hash, sent_at", ", 'sent', " + hash + ", now()"},
		{"an expiry without a hash", "chk_exams_token_pair", ", token_expiry", ", now()"},
		{"a sent exam without a link", "chk_exams_sent", ", status, sent_at", ", 'sent', now()"},
		{"a sent exam without a sent time", "chk_exams_sent", ", status, access_token_hash, token_expiry",
			", 'sent', decode(repeat('ef', 32), 'hex'), now()"},
		{"a started draft", "chk_exams_started", ", started_at", ", now()"},
		{"a deadline before the start", "chk_exams_deadline", ", deadline_at", ", now()"},
		{"submitted without a start", "chk_exams_submitted", ", status, access_token_hash, token_expiry, sent_at, submitted_at",
			", 'submitted', decode(repeat('12', 32), 'hex'), now(), now(), now()"},
		{"graded without a score", "chk_exams_graded",
			", status, access_token_hash, token_expiry, sent_at, started_at, submitted_at, graded_at, grader",
			", 'graded', decode(repeat('34', 32), 'hex'), now(), now(), now(), now(), now(), 'llm'"},
		{"graded without a grader", "chk_exams_graded",
			", status, access_token_hash, token_expiry, sent_at, started_at, submitted_at, graded_at, total_score, ai_recommendation",
			", 'graded', decode(repeat('56', 32), 'hex'), now(), now(), now(), now(), now(), 80, '谨慎'"},
		{"an unknown submit kind", "chk_exams_submit_kind", ", submit_kind", ", 'robot'"},
		{"an unknown grader", "chk_exams_grader", ", grader", ", 'gpt'"},
		{"a negative paste count", "chk_exams_counters", ", paste_count", ", -1"},
		{"negative late seconds", "chk_exams_counters", ", late_seconds", ", -5"},
		{"a negative save number", "chk_exams_counters", ", save_seq", ", -1"},
		{"a score above 100", "chk_exams_score_range", ", total_score", ", 101"},
		{"a score below 0", "chk_exams_score_range", ", total_score", ", -1"},
		{"an unknown status", "written_exams_status_check", ", status, access_token_hash, token_expiry, sent_at",
			", 'expired', decode(repeat('78', 32), 'hex'), now(), now()"},
		{"an unknown recommendation", "written_exams_ai_recommendation_check", ", ai_recommendation", ", '录用'"},
	}
	for _, c := range cases {
		var err error
		switch c.name {
		case "questions that is not an object":
			_, err = env.Pool.Exec(t.Context(), `INSERT INTO written_exams (candidate_id, questions, created_by_user_id) VALUES ($1, '[]', 'u')`, cid)
		default:
			err = insert(c.cols, c.vals)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != c.constraint {
			t.Errorf("%s: want %s to refuse it, got %v", c.name, c.constraint, err)
		}
	}

	// the same hash twice: the unique constraint
	err := insert(", status, access_token_hash, token_expiry, sent_at", ", 'sent', "+hash+", now() + interval '7 days', now()")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "uq_written_exams_token_hash" {
		t.Errorf("a hash that is already used must be refused by uq_written_exams_token_hash, got %v", err)
	}
}

// The plaintext token column is gone: nothing can keep a link in the clear.
func TestRecruitExamHasNoPlaintextTokenColumn(t *testing.T) {
	env := testutil.New(t)
	if n := env.QueryInt(t, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'written_exams' AND column_name = 'access_token'`); n != 0 {
		t.Fatal("written_exams still has the plaintext access_token column")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'written_exams' AND column_name = 'access_token_hash'`); n != 1 {
		t.Fatal("written_exams has no access_token_hash column")
	}
}

// The candidate's exams go with the candidate (ON DELETE CASCADE), the vacancy's go to NULL (000046): the job title
// snapshot is what still names the vacancy.
func TestRecruitExamKeepsAJobTitleSnapshot(t *testing.T) {
	env := testutil.New(t)
	cid := env.Candidate(t, "Snapshot", 0, "t-rec-a")
	env.Exec(t, `INSERT INTO written_exams (candidate_id, questions, created_by_user_id, job_title) VALUES ($1, '{}', 'u', $2)`, cid, strings.Repeat("岗", 128))
	if n := env.QueryInt(t, `SELECT count(*) FROM written_exams WHERE job_title IS NOT NULL`); n != 1 {
		t.Fatal("the job title snapshot was not stored")
	}
}
