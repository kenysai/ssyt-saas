package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Service holds the recruitment business rules. Every method reads and writes candidates through the
// repository, which applies the owner scope of ctx (datascope.Owner) to every query.
type Service struct {
	repo *Repository
	// files and wake are set by the resume intake (NewIntake, SetWake): the store whose file goes with a candidate
	// that is deleted for good, and the call that wakes the analysis worker after something was queued.
	files FileStore
	wake  func()
	// employees is the employee module, set by Handler.WithEmployees: the candidate-to-employee routes need it.
	employees EmployeeCreator
}

// NewService creates the service.
func NewService(repo *Repository) *Service { return &Service{repo: repo} }

const (
	maxCandidateListPage = 500
	maxTrashListPage     = 200
	maxNameLen           = 64
	maxEmailLen          = 128
	maxCityLen           = 64
	maxExpectedSalaryLen = 64
	maxSourceLen         = 32
	defaultCity          = "未知"
	maxStabilityQA       = 50
	maxStabilityQAText   = 2000
	maxRecommendNoteLen  = 2000
	maxStabilityText     = 10000
	maxTrashBatch        = 1000
)

// maxPage bounds the page number: far beyond any real list, and small enough that (page-1)*page_size cannot
// overflow into a negative OFFSET.
const maxPage = 1000000

// checkPage rejects a page number outside 1..maxPage. The handlers default an absent page to 1.
func checkPage(page int) error {
	if page < 1 || page > maxPage {
		return invalid("page", fmt.Sprintf("页码必须在 1 到 %d 之间", maxPage))
	}
	return nil
}

// clampPageSize applies the default page size and the cap.
func clampPageSize(size, max int) int {
	if size < 1 {
		size = 20
	}
	if size > max {
		size = max
	}
	return size
}

// ---------------------------------------------------------------- reading

// ListCandidates is the candidate list (see CandidateFilter).
func (s *Service) ListCandidates(ctx context.Context, f *CandidateFilter) (*Page[CandidateListItem], error) {
	switch f.Scope {
	case "":
		f.Scope = string(ScopePipeline)
	case string(ScopePipeline), string(ScopePool), ScopeAll:
	default:
		return nil, ErrInvalidScope
	}
	if _, ok := sortOrders[f.Sort]; f.Sort != "" && !ok {
		return nil, ErrInvalidSort
	}
	for _, st := range f.StatusIn {
		if !st.Valid() {
			return nil, ErrInvalidStatus
		}
	}
	if f.Status != "" && !Status(f.Status).Valid() {
		return nil, ErrInvalidStatus
	}
	if err := checkPage(f.Page); err != nil {
		return nil, err
	}
	f.PageSize = clampPageSize(f.PageSize, maxCandidateListPage)
	return s.repo.ListCandidates(ctx, f)
}

// CreatorOptions lists the people who entered the candidates the request can see.
func (s *Service) CreatorOptions(ctx context.Context) ([]CreatorOption, error) {
	return s.repo.CreatorOptions(ctx)
}

// GetCandidate reads one live candidate.
func (s *Service) GetCandidate(ctx context.Context, id int) (*CandidateDetail, error) {
	return s.repo.GetCandidate(ctx, s.repo.pool, id)
}

// ---------------------------------------------------------------- field cleaning

// text reads an optional text field of a partial update: ok is false when it was not sent; null counts as "".
func text(o Opt[string], field string, max int) (v string, ok bool, err error) {
	if !o.Set {
		return "", false, nil
	}
	v = strings.TrimSpace(o.Or(""))
	if utf8.RuneCountInString(v) > max {
		return "", false, tooLong(field, max, fmt.Sprintf("%s不能超过 %d 个字符", fieldLabel(field), max))
	}
	return v, true, nil
}

// number reads an optional non-negative integer field of a partial update; null clears it.
func number(o Opt[int], field string) (v *int, ok bool, err error) {
	if !o.Set {
		return nil, false, nil
	}
	if o.Value != nil && *o.Value < 0 {
		return nil, false, invalid(field, fieldLabel(field)+"不能为负数")
	}
	return o.Value, true, nil
}

var fieldLabels = map[string]string{
	"name": "姓名", "phone": "手机号", "email": "邮箱", "base_city": "Base 城市", "age": "年龄",
	"years_of_experience": "工作年限", "expected_salary": "期望薪资", "source": "渠道来源",
	"stability_assessment": "稳定性评估", "job_id": "职位", "note": "备注",
}

func fieldLabel(field string) string {
	if l, ok := fieldLabels[field]; ok {
		return l
	}
	return field
}

func intText(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func strText(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func sameInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// phoneTaken turns "this number is held by a live candidate" into the 409. The holder is named only when the
// request may see it (FindPhoneHolder).
func (s *Service) phoneTaken(ctx context.Context, phone string, exceptID int, restoring bool) error {
	holder, err := s.repo.FindPhoneHolder(ctx, phone, exceptID)
	if err != nil {
		return err
	}
	if holder == nil {
		return nil
	}
	return &PhoneTakenError{Conflict: holder.Visible(), Restoring: restoring}
}

// checkPhoneFree fails with a PhoneTakenError when phone belongs to another live candidate. The placeholder
// number is never compared.
func (s *Service) checkPhoneFree(ctx context.Context, phone string, exceptID int) error {
	if IsPlaceholderPhone(phone) {
		return nil
	}
	return s.phoneTaken(ctx, phone, exceptID, false)
}

// phoneRace handles the unique index firing after the pre-check passed (two people entering the same number at
// once): it names the winner.
func (s *Service) phoneRace(ctx context.Context, phone string, exceptID int, err error) error {
	if !errors.Is(err, errPhoneUnique) {
		return err
	}
	if taken := s.phoneTaken(ctx, phone, exceptID, false); taken != nil {
		return taken
	}
	return err
}

func (s *Service) requireJob(ctx context.Context, q Querier, jobID int) error {
	ok, err := s.repo.JobExists(ctx, q, jobID)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("job_id", "职位不存在")
	}
	return nil
}

// ---------------------------------------------------------------- create

// CreateCandidate enters a candidate by hand: pipeline, status 待审, owned by the actor.
func (s *Service) CreateCandidate(ctx context.Context, actor Actor, req *CreateCandidateRequest) (*CandidateDetail, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, ErrNameRequired
	}
	if utf8.RuneCountInString(req.Name) > maxNameLen {
		return nil, tooLong("name", maxNameLen, "姓名不能超过 64 个字符")
	}
	if strings.TrimSpace(req.Phone) == "" {
		return nil, ErrPhoneRequired
	}
	phone, ok := storedPhone(req.Phone)
	if !ok {
		return nil, ErrPhoneInvalid
	}
	req.ResumeText = strings.TrimSpace(req.ResumeText)
	if req.ResumeText == "" {
		return nil, ErrResumeTextRequired
	}
	if req.Email != nil {
		e := strings.TrimSpace(*req.Email)
		if utf8.RuneCountInString(e) > maxEmailLen {
			return nil, tooLong("email", maxEmailLen, "邮箱不能超过 128 个字符")
		}
		req.Email = nullable(e)
	}
	req.BaseCity = strings.TrimSpace(req.BaseCity)
	if utf8.RuneCountInString(req.BaseCity) > maxCityLen {
		return nil, tooLong("base_city", maxCityLen, "Base 城市不能超过 64 个字符")
	}
	req.ExpectedSalary = strings.TrimSpace(req.ExpectedSalary)
	if utf8.RuneCountInString(req.ExpectedSalary) > maxExpectedSalaryLen {
		return nil, tooLong("expected_salary", maxExpectedSalaryLen, "期望薪资不能超过 64 个字符")
	}
	req.Source = strings.TrimSpace(req.Source)
	if utf8.RuneCountInString(req.Source) > maxSourceLen {
		return nil, tooLong("source", maxSourceLen, "渠道来源不能超过 32 个字符")
	}
	req.StabilityAssessment = strings.TrimSpace(req.StabilityAssessment)
	for field, v := range map[string]*int{"age": req.Age, "years_of_experience": req.YearsOfExperience} {
		if v != nil && *v < 0 {
			return nil, invalid(field, fieldLabel(field)+"不能为负数")
		}
	}
	if req.JobID != nil {
		if err := s.requireJob(ctx, s.repo.pool, *req.JobID); err != nil {
			return nil, err
		}
	}
	// The Base城市: a dictionary code or the hand-typed text, never both (they are exclusive at the database too).
	// A create always names it, so neither channel carrying a value is the default text.
	sel, _, err := selectCity(true, req.DistrictCode, &req.BaseCity)
	if err != nil {
		return nil, err
	}
	if sel.code != nil {
		if err := s.checkDistrict(ctx, *sel.code); err != nil {
			return nil, err
		}
		req.DistrictCode = sel.code
		req.BaseCity = ""
	} else {
		req.DistrictCode = nil
		if req.BaseCity == "" {
			req.BaseCity = defaultCity
		}
	}
	if err := s.checkPhoneFree(ctx, phone, 0); err != nil {
		return nil, err
	}

	var id int
	err = s.repo.InTx(ctx, func(tx pgx.Tx) error {
		var err error
		if id, err = s.repo.InsertCandidate(ctx, tx, req, phone, actor.ID); err != nil {
			return s.phoneRace(ctx, phone, 0, err)
		}
		return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: id, Type: EventCreated, Content: createdContent(actor.Name), Operator: &actor.ID,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetCandidate(ctx, s.repo.pool, id)
}

// ---------------------------------------------------------------- update

// UpdateCandidate changes the fields that were sent. The status is not one of them (see ChangeStatus).
func (s *Service) UpdateCandidate(ctx context.Context, actor Actor, id int, req *UpdateCandidateRequest) (*CandidateDetail, error) {
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, id, stateLive)
		if err != nil {
			return err
		}
		var sets []colVal
		var changes []fieldChange
		var events []TimelineEvent
		event := func(t EventType, content, from, to string) {
			events = append(events, TimelineEvent{CandidateID: id, Type: t, Content: content, From: from, To: to, Operator: &actor.ID})
		}

		if req.Name.Set {
			v, _, err := text(req.Name, "name", maxNameLen)
			if err != nil {
				return err
			}
			if v == "" {
				return ErrNameRequired
			}
			if v != row.Name {
				sets = append(sets, colVal{"name", v})
				changes = append(changes, fieldChange{"姓名", row.Name, v})
			}
		}
		newPhone := ""
		if req.Phone.Set {
			if strings.TrimSpace(req.Phone.Or("")) == "" {
				return ErrPhoneRequired
			}
			p, ok := storedPhone(req.Phone.Or(""))
			if !ok {
				return ErrPhoneInvalid
			}
			if p != row.Phone {
				if err := s.checkPhoneFree(ctx, p, id); err != nil {
					return err
				}
				newPhone = p
				sets = append(sets, colVal{"phone", p})
				changes = append(changes, fieldChange{"手机号", row.Phone, p})
			}
		}
		if v, ok, err := text(req.Email, "email", maxEmailLen); err != nil {
			return err
		} else if ok && v != strText(row.Email) {
			sets = append(sets, colVal{"email", nullable(v)})
			changes = append(changes, fieldChange{"邮箱", strText(row.Email), v})
		}
		// The Base城市: the two channels are one field. Sending either changes both columns (a code empties the
		// text and the other way round); sending both with a value is RECRUIT_CITY_CONFLICT, and a blank one is
		// "not filled in" (未知).
		if sel, ok, err := selectCity(req.BaseCity.Set || req.DistrictCode.Set, req.DistrictCode.Value, req.BaseCity.Value); err != nil {
			return err
		} else if ok {
			if sel.code != nil {
				if err := s.checkDistrict(ctx, *sel.code); err != nil {
					return err
				}
			} else if sel.text == nil {
				t := defaultCity
				sel.text = &t
			} else if utf8.RuneCountInString(*sel.text) > maxCityLen {
				return tooLong("base_city", maxCityLen, "Base 城市不能超过 64 个字符")
			}
			old := candidateCity(row)
			if !sameCity(old, sel) {
				oldName, err := s.cityName(ctx, old)
				if err != nil {
					return err
				}
				newName, err := s.cityName(ctx, sel)
				if err != nil {
					return err
				}
				sets = append(sets, colVal{"base_city", sel.text}, colVal{"district_code", sel.code})
				changes = append(changes, fieldChange{"Base 城市", oldName, newName})
			}
		}
		if v, ok, err := number(req.Age, "age"); err != nil {
			return err
		} else if ok && !sameInt(v, row.Age) {
			sets = append(sets, colVal{"age", v})
			changes = append(changes, fieldChange{"年龄", intText(row.Age), intText(v)})
		}
		if v, ok, err := number(req.YearsOfExperience, "years_of_experience"); err != nil {
			return err
		} else if ok && !sameInt(v, row.Years) {
			sets = append(sets, colVal{"years_of_experience", v})
			changes = append(changes, fieldChange{"工作年限", intText(row.Years), intText(v)})
		}
		if v, ok, err := text(req.ExpectedSalary, "expected_salary", maxExpectedSalaryLen); err != nil {
			return err
		} else if ok && v != row.ExpectedSalary {
			sets = append(sets, colVal{"expected_salary", v})
			changes = append(changes, fieldChange{"期望薪资", row.ExpectedSalary, v})
		}
		if v, ok, err := text(req.Source, "source", maxSourceLen); err != nil {
			return err
		} else if ok && v != row.Source {
			sets = append(sets, colVal{"source", v})
			changes = append(changes, fieldChange{"渠道来源", row.Source, v})
		}
		if v, ok, err := text(req.StabilityAssessment, "stability_assessment", maxStabilityText); err != nil {
			return err
		} else if ok && v != row.StabilityAssessment {
			sets = append(sets, colVal{"stability_assessment", v})
			event(EventStabilityUpdate, stabilityUpdatedContent(v), "", "")
		}
		if req.StabilityQA.Set {
			qa, err := cleanStabilityQA(req.StabilityQA.Or(nil))
			if err != nil {
				return err
			}
			raw, _ := json.Marshal(qa)
			sets = append(sets, colVal{"stability_qa", string(raw)})
		}
		if req.JobID.Set {
			newJob := req.JobID.Value
			if newJob != nil && row.Scope == ScopePool {
				return ErrPoolCandidateNoJob
			}
			if !sameInt(newJob, row.JobID) {
				newTitle := ""
				if newJob != nil {
					title, _, err := s.repo.JobTitleAndTeam(ctx, tx, *newJob)
					if errors.Is(err, ErrJobNotFound) {
						return invalid("job_id", "职位不存在")
					}
					if err != nil {
						return err
					}
					newTitle = title
				}
				sets = append(sets, colVal{"job_id", newJob})
				event(EventJobChanged, jobChangedContent(row.JobTitle, newTitle), "", "")
			}
		}

		if err := s.repo.UpdateColumns(ctx, tx, id, sets); err != nil {
			return s.phoneRace(ctx, newPhone, id, err)
		}
		if len(changes) > 0 {
			if err := s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
				CandidateID: id, Type: EventInfoUpdated, Content: infoUpdatedContent(changes), Operator: &actor.ID,
			}); err != nil {
				return err
			}
		}
		for _, e := range events {
			if err := s.repo.AddTimelineEvent(ctx, tx, e); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetCandidate(ctx, s.repo.pool, id)
}

func cleanStabilityQA(in []StabilityQA) ([]StabilityQA, error) {
	if len(in) > maxStabilityQA {
		return nil, invalid("stability_qa", "稳定性问答不能超过 50 条")
	}
	out := make([]StabilityQA, 0, len(in))
	for _, qa := range in {
		q, a := strings.TrimSpace(qa.Question), strings.TrimSpace(qa.Answer)
		if utf8.RuneCountInString(q) > maxStabilityQAText || utf8.RuneCountInString(a) > maxStabilityQAText {
			return nil, tooLong("stability_qa", maxStabilityQAText, "稳定性问答的单条内容不能超过 2000 个字符")
		}
		if q == "" && a == "" {
			continue
		}
		out = append(out, StabilityQA{Question: q, Answer: a})
	}
	return out, nil
}

// ---------------------------------------------------------------- status

// applyStatusChange is the only place that writes a candidate's status and rejection audit fields (through
// applyStatus). It writes the 状态变更 event in the same transaction, but only when the status really changed;
// saying 淘汰 again just refreshes the reason. Every path that moves a candidate (manual change,
// re-recommendation, and later interviews and offers) goes through it.
func (s *Service) applyStatusChange(ctx context.Context, tx pgx.Tx, row *candidateRow, ch StatusChange, operator string) (changed bool, err error) {
	return s.applyStatus(ctx, tx, row, ch, statusOpts{Operator: &operator})
}

// statusOpts says how applyStatus records a change that did not come from a signed-in user's manual action.
type statusOpts struct {
	// Operator is who did it; nil = nobody (the candidate through a public link): the timeline event has no
	// operator and a rejection no rejected_by.
	Operator *string
	// Content replaces the text of the 状态变更 event.
	Content string
	// NoEvent leaves the 状态变更 event out: the caller writes its own, more specific event (an offer decision).
	NoEvent bool
}

// applyStatus is applyStatusChange with options. It is the one function that writes the status.
func (s *Service) applyStatus(ctx context.Context, tx pgx.Tx, row *candidateRow, ch StatusChange, opts statusOpts) (changed bool, err error) {
	// a reserved candidate cannot be hired: it would count for no vacancy (the same rule as entering the pool)
	if row.Scope == ScopePool && (ch.To == StatusPendingOnboard || ch.To == StatusOnboarded) {
		return false, ErrPoolStatusBlocked
	}
	changed = row.Status != ch.To
	if !changed && ch.To != StatusRejected {
		return false, nil
	}
	by := ""
	if opts.Operator != nil {
		by = *opts.Operator
	}
	if err := s.repo.WriteStatus(ctx, tx, row.ID, ch.To, ch.Rejection, by); err != nil {
		return false, fmt.Errorf("write status: %w", err)
	}
	if changed && !opts.NoEvent {
		ev := TimelineEvent{CandidateID: row.ID, Type: EventStatusChange, From: string(row.Status), To: string(ch.To), Operator: opts.Operator}
		if ch.Rejection != nil {
			ev.Content = rejectionContent(*ch.Rejection)
		}
		if opts.Content != "" {
			ev.Content = opts.Content
		}
		if err := s.repo.AddTimelineEvent(ctx, tx, ev); err != nil {
			return false, err
		}
	}
	row.Status = ch.To
	return changed, nil
}

// ChangeStatus is the manual status change. Two statuses are not reached by hand alone: 待入职 needs an accepted
// offer and 已入职 needs the employee record the onboarding made (the server sets both on those paths, which do not
// come through here). Rejecting also voids the offers the candidate had accepted: they did not join, so an accepted
// offer must not stay accepted.
func (s *Service) ChangeStatus(ctx context.Context, actor Actor, id int, req *ChangeStatusRequest) (*CandidateDetail, error) {
	ch, err := ManualStatus(req.Status, &Rejection{Reason: req.Reason, Note: req.Note})
	if err != nil {
		return nil, err
	}
	err = s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, id, stateLive)
		if err != nil {
			return err
		}
		if ch.To == StatusPendingOnboard && row.Scope != ScopePool {
			// an offer in the pool cannot be accepted, so applyStatus answers the pool rule for it below
			ids, err := s.repo.AcceptedOfferIDs(ctx, tx, id)
			if err != nil {
				return fmt.Errorf("accepted offers: %w", err)
			}
			if len(ids) == 0 {
				return ErrOnboardNeedsOffer
			}
		}
		if ch.To == StatusOnboarded && row.Scope != ScopePool {
			// 已入职 means the person started: the employee record the onboarding made must exist
			live, err := s.repo.HasLiveEmployee(ctx, tx, id)
			if err != nil {
				return fmt.Errorf("employee record: %w", err)
			}
			if !live {
				return ErrOnboardedNeedsEmployee
			}
		}
		if _, err = s.applyStatusChange(ctx, tx, row, ch, actor.ID); err != nil {
			return err
		}
		if ch.To == StatusRejected {
			return s.voidAcceptedOffers(ctx, tx, id, actor.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetCandidate(ctx, s.repo.pool, id)
}

// voidAcceptedOffers voids the offers the candidate accepted, writing the timeline event of each in the same
// transaction as the rejection. An offer that is not accepted is left as it is.
func (s *Service) voidAcceptedOffers(ctx context.Context, tx pgx.Tx, candidateID int, operator string) error {
	ids, err := s.repo.AcceptedOfferIDs(ctx, tx, candidateID)
	if err != nil {
		return fmt.Errorf("accepted offers: %w", err)
	}
	for _, offerID := range ids {
		if _, err := OfferTransition(OfferAccepted, OfferVoid); err != nil {
			return err
		}
		if err := s.repo.SetOfferStatus(ctx, tx, offerID, OfferVoided); err != nil {
			return fmt.Errorf("void offer: %w", err)
		}
		if err := s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: candidateID, Type: EventOfferVoided, Content: offerVoidedContent, Operator: &operator,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- talent pool and recommendation

// ToPool puts a candidate into the talent pool.
func (s *Service) ToPool(ctx context.Context, actor Actor, id int, req *ToPoolRequest) (*CandidateDetail, error) {
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, id, stateAny)
		if err != nil {
			return err
		}
		if row.DeletedAt != nil {
			return ErrInTrash
		}
		patch, err := ToPool(row.Scope, row.Status, PoolInput{Reason: req.Reason, Direction: req.Direction, Tags: req.Tags, Note: req.Note})
		if err != nil {
			return err
		}
		if open, err := s.repo.HasSentOffer(ctx, tx, id); err != nil {
			return err
		} else if open {
			return ErrPoolHasOpenOffer
		}
		if err := s.repo.MoveToPool(ctx, tx, id, patch, actor.ID); err != nil {
			return fmt.Errorf("move to pool: %w", err)
		}
		return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: id, Type: EventPooled, Content: pooledContent(row.JobTitle, patch.Reason, patch.Note), Operator: &actor.ID,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetCandidate(ctx, s.repo.pool, id)
}

// Recommend sends a rejected candidate to another vacancy, or activates a talent pool candidate on one.
func (s *Service) Recommend(ctx context.Context, actor Actor, id int, req *RecommendRequest) (*CandidateDetail, error) {
	req.Note = strings.TrimSpace(req.Note)
	if req.JobID <= 0 {
		return nil, invalid("job_id", "请选择目标岗位")
	}
	if utf8.RuneCountInString(req.Note) > maxRecommendNoteLen {
		return nil, tooLong("note", maxRecommendNoteLen, "备注不能超过 2000 个字符")
	}
	queued := false
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, id, stateLive)
		if err != nil {
			return err
		}
		fromPool, err := CanRecommend(row.Scope, row.Status, row.JobID, req.JobID)
		if err != nil {
			return err
		}
		newTitle, newTeam, err := s.repo.JobTitleAndTeam(ctx, tx, req.JobID)
		if errors.Is(err, ErrJobNotFound) {
			return ErrTargetJobNotFound
		}
		if err != nil {
			return err
		}
		if open, err := s.repo.JobIsOpen(ctx, tx, req.JobID); err != nil {
			return err
		} else if !open {
			return ErrTargetJobClosed
		}
		patch := Recommend(fromPool, req.JobID)
		if err := s.repo.HangOnJob(ctx, tx, id, patch.JobID, patch.LeavePool); err != nil {
			return fmt.Errorf("hang on job: %w", err)
		}
		if fromPool {
			// a pool candidate has no match score until it has a vacancy: activating it is what asks for one
			if err := s.repo.EnqueueAnalysis(ctx, tx, id); err != nil {
				return err
			}
			queued = true
		}
		oldTitle := row.JobTitle
		if oldTitle == "" {
			oldTitle = noJobText
		}
		oldLabel, newLabel := jobLabel(row.TeamName, oldTitle), jobLabel(newTeam, newTitle)
		evType := EventRecommended
		if fromPool {
			evType = EventPoolActivated
		}
		if err := s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: id, Type: evType, Content: recommendContent(oldLabel, newLabel, req.Note),
			From: oldLabel, To: newLabel, Operator: &actor.ID,
		}); err != nil {
			return err
		}
		_, err = s.applyStatusChange(ctx, tx, row, patch.Status, actor.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if queued {
		s.wakeWorker()
	}
	return s.repo.GetCandidate(ctx, s.repo.pool, id)
}

// ---------------------------------------------------------------- timeline

// ListTimeline returns a candidate's history, newest first. A candidate in the recycle bin has one too.
func (s *Service) ListTimeline(ctx context.Context, id int) ([]TimelineItem, error) {
	if err := s.repo.requireVisible(ctx, id); err != nil {
		return nil, err
	}
	return s.repo.ListTimeline(ctx, id)
}

// AddNote writes a communication note (on a candidate in the recycle bin as well, as rims allows).
func (s *Service) AddNote(ctx context.Context, actor Actor, id int, content string) (*TimelineItem, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, ErrNoteRequired
	}
	if utf8.RuneCountInString(content) > maxNoteLen {
		return nil, ErrNoteTooLong
	}
	var item *TimelineItem
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := s.repo.LockCandidate(ctx, tx, id, stateAny); err != nil {
			return err
		}
		var err error
		item, err = s.repo.AddNote(ctx, tx, id, content, actor.ID)
		return err
	})
	return item, err
}

// DeleteNote removes a note: only notes (never the system's events), and only your own unless you are an
// administrator; the candidate may be in the recycle bin. A note without an operator (written by the system)
// can be deleted by an administrator only: rims lets anyone, the port is stricter on purpose.
func (s *Service) DeleteNote(ctx context.Context, actor Actor, id, eventID int) error {
	return s.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := s.repo.LockCandidate(ctx, tx, id, stateAny); err != nil {
			return err
		}
		ev, err := s.repo.GetTimelineItem(ctx, tx, id, eventID)
		if err != nil {
			return err
		}
		if ev.EventType != EventNote {
			return ErrNotANote
		}
		if !actor.IsAdmin && (ev.OperatorUserID == nil || *ev.OperatorUserID != actor.ID) {
			return ErrNotYourNote
		}
		return s.repo.DeleteTimelineEvent(ctx, tx, id, eventID)
	})
}
