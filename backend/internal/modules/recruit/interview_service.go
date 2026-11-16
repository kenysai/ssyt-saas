package recruit

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	maxInterviewerNameLen = 64
	maxMeetingPlatformLen = 32
	maxTechnicalFeedback  = 10000
	maxParseText          = 5000
	maxCalendarSpan       = 45 * 24 * time.Hour
	maxRoundNumber        = 100 // far above any real hiring process, far below what the integer column holds
)

// noNUL refuses a NUL character: Postgres cannot store one in text, which would be a 500.
func noNUL(field, s string) error {
	if strings.ContainsRune(s, 0) {
		return invalid(field, "内容含有无法保存的字符")
	}
	return nil
}

// Every interview write locks the candidate first (LockCandidate: its owner scope, not in the recycle bin), so
// a candidate the request may not see, or that is trashed, or that does not exist, answers 404
// RECRUIT_CANDIDATE_NOT_FOUND for every interview route alike. That lock also puts the round numbers and the
// status moves of one candidate in order.

// ---------------------------------------------------------------- field cleaning

// parseAppointment reads an appointment time: RFC 3339 with a zone, in a year an interview can be in.
func parseAppointment(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, ErrAppointmentRequired
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, invalid("appointment_time", "面试时间格式不正确（需要带时区，如 2026-05-25T10:00:00+08:00）")
	}
	if y := t.UTC().Year(); y < minInterviewYear || y > maxInterviewYear {
		return time.Time{}, invalid("appointment_time", "面试时间不在有效范围内")
	}
	return t, nil
}

func cleanInterviewer(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ErrInterviewerRequired
	}
	if err := noNUL("interviewer_name", s); err != nil {
		return "", err
	}
	if utf8.RuneCountInString(s) > maxInterviewerNameLen {
		return "", tooLong("interviewer_name", maxInterviewerNameLen, "面试官姓名不能超过 64 个字符")
	}
	return s, nil
}

func cleanRound(n int) error {
	if n < 1 {
		return invalid("round_number", "面试轮次必须大于等于 1")
	}
	if n > maxRoundNumber {
		return invalid("round_number", "面试轮次不能超过 100")
	}
	return nil
}

func cleanResult(s string) (InterviewResult, error) {
	r := InterviewResult(s)
	if !r.Valid() {
		return "", invalid("result", "面试结果不正确")
	}
	return r, nil
}

// cleanAdvance reads where a passed interview sends the candidate; "" is "not given".
func cleanAdvance(s string) (AdvanceTo, error) {
	a := AdvanceTo(s)
	if s != "" && !a.Valid() {
		return "", invalid("advance_to", "下一步去向不正确")
	}
	return a, nil
}

func cleanFeedbackText(s string) (string, error) {
	if err := noNUL("technical_feedback", s); err != nil {
		return "", err
	}
	if utf8.RuneCountInString(s) > maxTechnicalFeedback {
		return "", tooLong("technical_feedback", maxTechnicalFeedback, "技术反馈不能超过 10000 个字符")
	}
	return s, nil
}

// cleanMeetingLink trims a link: "" is no link (nil); anything else must be http(s) and fit the column. A
// javascript: link is never stored: the page shows it as a clickable link.
func cleanMeetingLink(s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if err := noNUL("meeting_link", s); err != nil {
		return nil, err
	}
	if len(s) > maxMeetingLinkLen {
		return nil, tooLong("meeting_link", maxMeetingLinkLen, "会议链接不能超过 512 个字符")
	}
	if l := strings.ToLower(s); !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
		return nil, invalid("meeting_link", "会议链接必须以 http:// 或 https:// 开头")
	}
	return &s, nil
}

func cleanMeetingPlatform(s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if err := noNUL("meeting_platform", s); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(s) > maxMeetingPlatformLen {
		return nil, tooLong("meeting_platform", maxMeetingPlatformLen, "会议平台不能超过 32 个字符")
	}
	return &s, nil
}

// cleanInterviewerAccount checks that the interviewer's own account, when one is named, is a user that can be
// chosen (active, not deleted); "" is none.
func (s *Service) cleanInterviewerAccount(ctx context.Context, q Querier, id string) (*string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, nil
	}
	ok, err := s.repo.ActiveUserExists(ctx, q, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, invalid("interviewer_user_id", "关联账号不存在或已停用")
	}
	return &id, nil
}

// ---------------------------------------------------------------- reading

// ListInterviews returns a candidate's interviews, the latest first.
func (s *Service) ListInterviews(ctx context.Context, candidateID int) ([]Interview, error) {
	if err := s.repo.requireLive(ctx, candidateID); err != nil {
		return nil, err
	}
	return s.repo.ListInterviews(ctx, candidateID)
}

// InterviewerOptions lists the users who can be named as an interviewer's own account.
func (s *Service) InterviewerOptions(ctx context.Context) ([]InterviewerOption, error) {
	return s.repo.InterviewerOptions(ctx)
}

// InterviewRange is the calendar: the interviews between start and end (RFC 3339, both included, at most 45 days
// apart) of the candidates the request may see, optionally only those entered by creatorIDs.
func (s *Service) InterviewRange(ctx context.Context, startRaw, endRaw string, creatorIDs []string) ([]CalendarItem, error) {
	start, err := time.Parse(time.RFC3339, strings.TrimSpace(startRaw))
	if err != nil {
		return nil, invalid("start", "开始时间格式不正确（需要带时区的 RFC 3339 时间）")
	}
	end, err := time.Parse(time.RFC3339, strings.TrimSpace(endRaw))
	if err != nil {
		return nil, invalid("end", "结束时间格式不正确（需要带时区的 RFC 3339 时间）")
	}
	if end.Before(start) {
		return nil, invalid("end", "结束时间不能早于开始时间")
	}
	if end.Sub(start) > maxCalendarSpan {
		return nil, invalid("end", "查询区间不能超过 45 天")
	}
	return s.repo.InterviewsInRange(ctx, start, end, creatorIDs)
}

// ParseMeetingText reads a pasted meeting invitation. It makes no network call.
func (s *Service) ParseMeetingText(text string) (ParseResult, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return ParseResult{}, ErrMeetingTextRequired
	}
	if utf8.RuneCountInString(text) > maxParseText {
		return ParseResult{}, tooLong("text", maxParseText, "会议邀请文本不能超过 5000 个字符")
	}
	return ParseInvitation(text, time.Now()), nil
}

// ---------------------------------------------------------------- writing

// CreateInterview schedules an interview (result 待面试, the default) or records one that already happened. The
// candidate's status follows through applyStatusChange: scheduling moves 待审 / 待约面 to 面试中, a result moves
// it by the destination (OnInterviewResult). A candidate in the talent pool has no interviews.
func (s *Service) CreateInterview(ctx context.Context, actor Actor, candidateID int, req *CreateInterviewRequest) (*Interview, error) {
	var id int
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, candidateID, stateLive)
		if err != nil {
			return err
		}
		if row.Scope == ScopePool {
			return ErrPoolNoInterview
		}
		n := newInterview{CandidateID: candidateID, JobID: row.JobID, RecordedBy: actor.ID, Result: ResultPending}
		if n.InterviewerName, err = cleanInterviewer(req.InterviewerName); err != nil {
			return err
		}
		if n.At, err = parseAppointment(req.AppointmentTime); err != nil {
			return err
		}
		if req.Result != "" {
			if n.Result, err = cleanResult(req.Result); err != nil {
				return err
			}
		}
		adv, err := cleanAdvance(req.AdvanceTo)
		if err != nil {
			return err
		}
		if adv == "" {
			adv = AdvanceNextRound
		}
		if req.RoundNumber != nil {
			if err := cleanRound(*req.RoundNumber); err != nil {
				return err
			}
		}
		if n.TechnicalFeedback, err = cleanFeedbackText(req.TechnicalFeedback); err != nil {
			return err
		}
		if req.MeetingLink != nil {
			if n.MeetingLink, err = cleanMeetingLink(*req.MeetingLink); err != nil {
				return err
			}
		}
		if req.MeetingPlatform != nil {
			if n.MeetingPlatform, err = cleanMeetingPlatform(*req.MeetingPlatform); err != nil {
				return err
			}
		}
		if req.InterviewerUserID != nil {
			if n.InterviewerUserID, err = s.cleanInterviewerAccount(ctx, tx, *req.InterviewerUserID); err != nil {
				return err
			}
		}
		if req.RoundNumber != nil {
			n.Round = *req.RoundNumber
		} else {
			if n.Round, err = s.repo.NextRound(ctx, tx, candidateID); err != nil {
				return err
			}
			if err := cleanRound(n.Round); err != nil { // the candidate already holds the highest round there can be
				return err
			}
		}

		if id, err = s.repo.InsertInterview(ctx, tx, n); err != nil {
			return err
		}
		var content string
		var evType EventType
		var ch StatusChange
		var moves bool
		if n.Result == ResultPending {
			evType, content = EventInterviewScheduled, interviewScheduledContent(n.Round, n.At, n.InterviewerName)
			ch, moves = OnInterviewScheduled(row.Status)
		} else {
			evType, content = EventInterviewResult, interviewResultContent(n.Round, n.InterviewerName, n.Result)
			ch, moves = OnInterviewResult(row.Status, n.Result, adv, n.Round)
		}
		if err := s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: candidateID, Type: evType, Content: content, Operator: &actor.ID}); err != nil {
			return err
		}
		if moves {
			_, err = s.applyStatusChange(ctx, tx, row, ch, actor.ID)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetInterview(ctx, s.repo.pool, candidateID, id)
}

// UpdateInterview changes the fields that were sent. When the result really changed to a concrete one it is
// written to the timeline; the candidate moves by AdvanceTo, or, the first time a pending interview gets a
// concrete result, by next_round. Changing one concrete result into another moves nobody without AdvanceTo.
func (s *Service) UpdateInterview(ctx context.Context, actor Actor, candidateID, interviewID int, req *UpdateInterviewRequest) (*Interview, error) {
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, candidateID, stateLive)
		if err != nil {
			return err
		}
		old, err := s.repo.LockInterview(ctx, tx, candidateID, interviewID)
		if err != nil {
			return err
		}
		var sets []colVal
		round, name, result := old.Round, old.InterviewerName, old.Result

		if req.RoundNumber.Set {
			if req.RoundNumber.Value == nil {
				return invalid("round_number", "面试轮次不能为空")
			}
			if err := cleanRound(*req.RoundNumber.Value); err != nil {
				return err
			}
			round = *req.RoundNumber.Value
			sets = append(sets, colVal{"round_number", round})
		}
		if req.AppointmentTime.Set {
			at, err := parseAppointment(req.AppointmentTime.Or(""))
			if err != nil {
				return err
			}
			sets = append(sets, colVal{"appointment_time", at})
		}
		if req.InterviewerName.Set {
			if name, err = cleanInterviewer(req.InterviewerName.Or("")); err != nil {
				return err
			}
			sets = append(sets, colVal{"interviewer_name", name})
		}
		if req.InterviewerUserID.Set {
			// the account the interview already has is kept as it is, even if that user was deactivated since
			acct := old.InterviewerUserID
			if want := strings.TrimSpace(req.InterviewerUserID.Or("")); acct == nil || *acct != want {
				if acct, err = s.cleanInterviewerAccount(ctx, tx, want); err != nil {
					return err
				}
			}
			sets = append(sets, colVal{"interviewer_user_id", acct})
		}
		if req.Result.Set {
			if req.Result.Value == nil {
				return invalid("result", "面试结果不能为空")
			}
			if result, err = cleanResult(*req.Result.Value); err != nil {
				return err
			}
			sets = append(sets, colVal{"result", string(result)})
		}
		if req.TechnicalFeedback.Set {
			v, err := cleanFeedbackText(req.TechnicalFeedback.Or(""))
			if err != nil {
				return err
			}
			sets = append(sets, colVal{"technical_feedback", v})
		}
		if req.MeetingLink.Set {
			link, err := cleanMeetingLink(req.MeetingLink.Or(""))
			if err != nil {
				return err
			}
			sets = append(sets, colVal{"meeting_link", link})
		}
		if req.MeetingPlatform.Set {
			platform, err := cleanMeetingPlatform(req.MeetingPlatform.Or(""))
			if err != nil {
				return err
			}
			sets = append(sets, colVal{"meeting_platform", platform})
		}
		adv, err := cleanAdvance(req.AdvanceTo.Or(""))
		if err != nil {
			return err
		}

		if err := s.repo.UpdateInterviewColumns(ctx, tx, interviewID, sets, actor.ID); err != nil {
			return err
		}
		if result == old.Result || result == ResultPending {
			return nil
		}
		if err := s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: candidateID, Type: EventInterviewResult, Content: interviewResultContent(round, name, result), Operator: &actor.ID,
		}); err != nil {
			return err
		}
		if adv == "" && old.Result == ResultPending {
			adv = AdvanceNextRound
		}
		if adv == "" {
			return nil
		}
		if ch, moves := OnInterviewResult(row.Status, result, adv, round); moves {
			_, err = s.applyStatusChange(ctx, tx, row, ch, actor.ID)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetInterview(ctx, s.repo.pool, candidateID, interviewID)
}

// DeleteInterview removes an interview that has no passed / failed result (those are in the timeline, and
// correcting them is an edit). It writes no timeline event, like rims; the audit log records the request.
func (s *Service) DeleteInterview(ctx context.Context, candidateID, interviewID int) error {
	return s.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := s.repo.LockCandidate(ctx, tx, candidateID, stateLive); err != nil {
			return err
		}
		row, err := s.repo.LockInterview(ctx, tx, candidateID, interviewID)
		if err != nil {
			return err
		}
		if row.Result == ResultPass || row.Result == ResultFail {
			return ErrInterviewLocked
		}
		return s.repo.DeleteInterview(ctx, tx, interviewID)
	})
}

// IssueFeedbackToken returns the interviewer's feedback link. A link that is still valid (not expired, not
// answered yet) is returned again, unless rotate is set; otherwise a new token is made, valid for 7 days, and the
// "answered" mark is cleared. The old token stops working at once.
func (s *Service) IssueFeedbackToken(ctx context.Context, candidateID, interviewID int, rotate bool) (*FeedbackToken, error) {
	var out *FeedbackToken
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := s.repo.LockCandidate(ctx, tx, candidateID, stateLive); err != nil {
			return err
		}
		row, err := s.repo.LockInterview(ctx, tx, candidateID, interviewID)
		if err != nil {
			return err
		}
		now := time.Now()
		if !rotate && row.FeedbackToken != nil && row.FeedbackTokenExpiry != nil && row.FeedbackTokenExpiry.After(now) &&
			row.FeedbackSubmittedAt == nil {
			// In UTC, like the value this same field is given when it is made below: the database hands a timestamptz
			// back in the machine's own zone, and the same instant must not take two shapes on the wire (the frontend
			// and a caller comparing a reused link with the one it made would both see a difference that is not one).
			out = &FeedbackToken{Token: *row.FeedbackToken, Link: feedbackLink(*row.FeedbackToken), Expiry: row.FeedbackTokenExpiry.UTC()}
			return nil
		}
		token, err := newFeedbackToken()
		if err != nil {
			return fmt.Errorf("new feedback token: %w", err)
		}
		// PostgreSQL stores microseconds; return exactly the value a later reuse reads.
		expiry := now.Add(feedbackTokenTTL).UTC().Truncate(time.Microsecond)
		if err := s.repo.SetFeedbackToken(ctx, tx, interviewID, token, expiry); err != nil {
			return fmt.Errorf("set feedback token: %w", err)
		}
		out = &FeedbackToken{Token: token, Link: feedbackLink(token), Expiry: expiry}
		return nil
	})
	return out, err
}

// feedbackLink is the path of the public feedback page (relative to the site's address).
func feedbackLink(token string) string { return "/public/interview-feedback/" + token }
