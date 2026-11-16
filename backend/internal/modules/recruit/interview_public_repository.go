package recruit

import (
	"context"
	"errors"
	"fmt"

	"github.com/dgt-saas/backend/internal/modules/district"
	"github.com/jackc/pgx/v5"
)

// FindFeedbackTarget reads the interview that holds a feedback token, with the candidate's page data. A token
// that matches nothing, and an interview whose candidate is in the recycle bin, are both ErrFeedbackLinkInvalid.
// The caller says whose scope applies (ctx): the public link passes datascope.AllAccess, because the token is the
// authorisation; a context with no scope finds nothing.
func (r *Repository) FindFeedbackTarget(ctx context.Context, token string) (*feedbackTarget, error) {
	var a sqlArgs
	conds := []string{"i.feedback_token = " + a.Add(token), NotDeleted("c"), ownerCond(ctx, "c", &a)}
	t := &feedbackTarget{}
	err := r.pool.QueryRow(ctx, `
		SELECT i.id, i.candidate_id, i.round_number, i.appointment_time, i.interviewer_name, i.feedback_token_expiry,
		       i.feedback_submitted_at, c.name, COALESCE(c.base_city, ''), c.district_code, c.years_of_experience, c.education, c.work_experience,
		       c.project_experience, c.ai_parsed_info, c.interview_question_bank, j.title, tm.name
		FROM interviews i
		JOIN candidates c ON c.id = i.candidate_id
		LEFT JOIN job_vacancies j ON j.id = COALESCE(i.job_id, c.job_id)
		LEFT JOIN recruit_project_teams tm ON tm.id = j.project_team_id`+where(conds...), a.vals...).
		Scan(&t.InterviewID, &t.CandidateID, &t.Round, &t.At, &t.InterviewerName, &t.Expiry, &t.SubmittedAt,
			&t.CandidateName, &t.BaseCity, &t.DistrictCode, &t.Years, &t.Education, &t.Work, &t.Projects, &t.AIParsed, &t.Questions,
			&t.JobTitle, &t.TeamName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrFeedbackLinkInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("find feedback target: %w", err)
	}
	// the Base地 the page shows: the dictionary's name when the candidate has a code, else the city that was typed
	// (the code itself does not leave: the page shows no id of anything).
	if t.DistrictCode != nil {
		names, err := district.DisplayNames(ctx, r.pool, []string{*t.DistrictCode})
		if err != nil {
			return nil, err
		}
		t.DistrictName = names[*t.DistrictCode]
	}
	return t, nil
}

// submittedFeedback is the interview a submission was stored on.
type submittedFeedback struct {
	InterviewID, CandidateID, Round int
	InterviewerName                 string
}

// StoreFeedback writes the interviewer's text into the interview in one atomic statement, and only if the link is
// still open: not answered yet (feedback_submitted_at IS NULL), not expired, and its candidate not in the recycle
// bin. Two submissions at once cannot both win: the second finds the interview answered. ok is false when nothing
// was written.
func (r *Repository) StoreFeedback(ctx context.Context, q Querier, token, text string) (res *submittedFeedback, ok bool, err error) {
	var a sqlArgs
	tokenP, textP := a.Add(token), a.Add(text)
	conds := []string{"i.feedback_token = " + tokenP, "i.feedback_submitted_at IS NULL", "i.feedback_token_expiry >= now()",
		"c.id = i.candidate_id", NotDeleted("c"), ownerCond(ctx, "c", &a)}
	res = &submittedFeedback{}
	err = q.QueryRow(ctx, `
		UPDATE interviews AS i SET technical_feedback = `+textP+`, feedback_submitted_at = now(), updated_at = now()
		FROM candidates c`+where(conds...)+`
		RETURNING i.id, i.candidate_id, i.round_number, i.interviewer_name`, a.vals...).
		Scan(&res.InterviewID, &res.CandidateID, &res.Round, &res.InterviewerName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("store feedback: %w", err)
	}
	return res, true, nil
}
