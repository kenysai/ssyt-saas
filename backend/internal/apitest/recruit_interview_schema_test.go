//go:build integration

package apitest

import (
	"errors"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/jackc/pgx/v5/pgconn"
)

// Migration 000100: what the interviews table refuses on its own, whatever the code above it does.
func TestRecruitInterviewConstraints(t *testing.T) {
	env := testutil.New(t)
	cid := env.Candidate(t, "Schema", 0, "t-rec-a")
	insert := func(extraCols, extraVals string) error {
		_, err := env.Pool.Exec(t.Context(), `INSERT INTO interviews (candidate_id, appointment_time, interviewer_name, recorded_by_user_id`+extraCols+`)
			VALUES ($1, now(), 'Interviewer', 't-rec-a'`+extraVals+`)`, cid)
		return err
	}
	if err := insert("", ""); err != nil {
		t.Fatalf("a plain row must be accepted: %v", err)
	}
	strong := "'" + strings.Repeat("a", 43) + "'"
	if err := insert(", feedback_token, feedback_token_expiry", ", "+strong+", now() + interval '7 days'"); err != nil {
		t.Fatalf("a 43-character token with an expiry must be accepted: %v", err)
	}
	if err := insert(", meeting_link", ", 'HTTPS://meet.example.com/x'"); err != nil {
		t.Fatalf("an https link (any case) must be accepted: %v", err)
	}

	cases := []struct {
		name, constraint, cols, vals string
	}{
		{"blank interviewer", "chk_interviews_interviewer", "", ""},
		{"token without expiry", "chk_interviews_token_pair", ", feedback_token", ", " + strong},
		{"expiry without token", "chk_interviews_token_pair", ", feedback_token_expiry", ", now()"},
		{"short token (16 bytes of hex is 32 characters)", "chk_interviews_token_strength",
			", feedback_token, feedback_token_expiry", ", '" + strings.Repeat("a", 32) + "', now()"},
		{"submitted without a token", "chk_interviews_feedback_needs_token", ", feedback_submitted_at", ", now()"},
		{"javascript link", "chk_interviews_link_scheme", ", meeting_link", ", 'javascript:alert(1)'"},
		{"link without a scheme", "chk_interviews_link_scheme", ", meeting_link", ", 'meet.example.com/x'"},
	}
	for _, c := range cases {
		var err error
		if c.name == "blank interviewer" {
			_, err = env.Pool.Exec(t.Context(), `INSERT INTO interviews (candidate_id, appointment_time, interviewer_name, recorded_by_user_id)
				VALUES ($1, now(), '   ', 't-rec-a')`, cid)
		} else {
			err = insert(c.cols, c.vals)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != c.constraint {
			t.Errorf("%s: want %s to refuse it, got %v", c.name, c.constraint, err)
		}
	}
}
