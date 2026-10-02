package exam

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"go.uber.org/zap"
)

const (
	examTokenExpiry = 7 * 24 * time.Hour
)

var (
	ErrExamNotFound            = errors.New("exam not found")
	ErrExamAlreadySubmitted    = errors.New("exam already submitted")
	ErrExamNotSubmittable      = errors.New("exam is not in a state that accepts submission")
	ErrExamNotGradable         = errors.New("exam has not been submitted yet")
	ErrExamTokenExpired        = errors.New("exam link expired")
	ErrExamAIRequired          = errors.New("AI provider not configured, cannot generate or grade exams")
	ErrExamNoAnswerableContext = errors.New("candidate has no scored resume data to generate an exam from")
)

// examGenerateSystemPrompt is ported from rims-bodao's EXAM_GENERATE_PROMPT.
const examGenerateSystemPrompt = `你是一位资深的技术招聘笔试出题官。请根据候选人的背景与目标岗位 JD，为其定制一套笔试卷。

出题原则：
1. **千人千面**：题目必须紧扣候选人背景与该岗位 JD，不要出通用八股题。
2. **四个考察维度**，每道题必须标注其一：岗位核心技能、背景真实性核验、解决问题能力、基础知识。
3. **难度**按要求档位（初级/中级/高级）调整。
4. 题型只用四种：single_choice（单选）、multiple_choice（多选）、code（代码题）、short_answer（简答）。
   - 选择题必须给 4 个选项，options 每项以 "A. " "B. " "C. " "D. " 开头；answer 为字母（多选为字母数组）。
   - 简答/代码题给出 scoring_points（评分要点，判卷时据此打分）。
   - 代码题给出 language（如 python/java/javascript/sql），仅对技术岗位出；非技术岗位不要出代码题。
   - 代码题设计原则：候选人在网页简易编辑器作答，没有 IDE 的自动补全/报错提示，请勿要求从零默写大段可编译代码，优先用读代码/找bug/补全/思路题。
5. 各题 score 之和必须等于 total_score（默认 100）。

严格输出合法 JSON，禁止任何解释或 Markdown：
{
  "duration_minutes": 60,
  "total_score": 100,
  "questions": [
    {"id": 1, "type": "single_choice", "dimension": "基础知识", "question": "题干", "options": ["A. ...","B. ...","C. ...","D. ..."], "answer": "A", "score": 8},
    {"id": 2, "type": "code", "dimension": "岗位核心技能", "question": "题干", "language": "python", "scoring_points": "评分要点", "score": 20}
  ]
}`

// examGradeSystemPrompt is ported from rims-bodao's EXAM_GRADE_PROMPT.
const examGradeSystemPrompt = `你是一位资深的技术招聘笔试判卷官。输入是一套笔试题（含参考答案/评分要点）和候选人的作答。请逐题判分并给出总体评估。

判卷原则：
1. 选择题对照 answer 严格判分。
2. 简答/代码题对照 scoring_points 评估，按命中要点比例给分；代码题只读代码评估正确性与思路，忽略语法瑕疵。
3. per_question 必须覆盖每一道题，got 为该题得分，full 为该题满分 score。
4. dimension_scores 按四个考察维度汇总 got/full。
5. recommendation 只能取三者之一：「推荐进面」「谨慎」「不建议」。
6. interview_followups：把候选人答得薄弱或存疑之处，转成 2-4 条建议面试官追问的问题。

严格输出合法 JSON，禁止任何解释或 Markdown：
{
  "total_score": 78,
  "dimension_scores": {"基础知识": {"got": 16, "full": 20}},
  "per_question": [{"id": 1, "got": 8, "full": 8, "comment": "回答正确"}],
  "overall_comment": "整体评价",
  "strengths": ["亮点1"],
  "weaknesses": ["不足1"],
  "recommendation": "推荐进面",
  "interview_followups": ["追问1", "追问2"]
}`

type Service struct {
	repo *Repository
	ai   *aiclient.Client
}

func NewService(repo *Repository, ai *aiclient.Client) *Service {
	return &Service{repo: repo, ai: ai}
}

// GenerateExamStream generates an exam via streaming AI chat completion,
// invoking onChunk with each incremental text delta, then persisting the
// parsed questions as a new draft exam. Returns the created exam's ID.
// Mirrors rims-bodao's generate_exam SSE event sequence (the caller is
// responsible for translating onChunk calls into SSE frames).
func (s *Service) GenerateExamStream(ctx context.Context, candidateID int, req *GenerateExamRequest, createdBy int, onChunk func(text string)) (int, *QuestionSet, error) {
	if s.ai == nil || !s.ai.Configured() {
		return 0, nil, ErrExamAIRequired
	}

	candidate, err := s.repo.getCandidateInfo(ctx, candidateID)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return 0, nil, errors.New("candidate not found")
	}

	candidateContext := buildCandidateContext(candidate)
	if candidateContext == "" {
		return 0, nil, ErrExamNoAnswerableContext
	}

	var jobID *int
	var jdText, jobTitle string
	if recentJobID, err := s.repo.getMostRecentApplicationJobID(ctx, candidateID); err == nil && recentJobID > 0 {
		jobID = &recentJobID
		if job, _ := s.repo.getJobInfo(ctx, recentJobID); job != nil {
			jobTitle = job.Title
			var parts []string
			if job.Responsibilities != nil {
				parts = append(parts, *job.Responsibilities)
			}
			if job.Requirements != nil {
				parts = append(parts, *job.Requirements)
			}
			jdText = strings.Join(parts, "\n")
		}
	}

	userPrompt := buildExamGenerateUserPrompt(candidateContext, jdText, jobTitle, req)

	var accumulated strings.Builder
	err = s.ai.ChatStream(ctx, "exam_generate", examGenerateSystemPrompt, userPrompt, 0.5, func(chunk string) {
		accumulated.WriteString(chunk)
		onChunk(chunk)
	})
	if err != nil {
		return 0, nil, fmt.Errorf("exam generation stream failed: %w", err)
	}

	var raw questionSetRaw
	if err := json.Unmarshal([]byte(extractJSONObject(accumulated.String())), &raw); err != nil {
		return 0, nil, fmt.Errorf("failed to parse generated exam: %w", err)
	}
	qs := normalizeQuestionSet(&raw)
	if len(qs.Questions) == 0 {
		return 0, nil, errors.New("AI did not produce any valid questions")
	}

	timeLimitSeconds := req.TimeLimitMinutes * 60
	if timeLimitSeconds == 0 {
		timeLimitSeconds = qs.DurationMinutes * 60
	}

	questionsJSON, err := json.Marshal(qs)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to marshal questions: %w", err)
	}
	questionsStr := string(questionsJSON)

	exam := &WrittenExam{
		CandidateID:      candidateID,
		Status:           StatusDraft,
		Difficulty:       req.Difficulty,
		Questions:        &questionsStr,
		TimeLimitSeconds: timeLimitSeconds,
	}
	if jobID != nil {
		exam.JobID = jobID
	}
	if createdBy > 0 {
		exam.CreatedBy = &createdBy
	}

	if err := s.repo.CreateExam(ctx, exam); err != nil {
		return 0, nil, fmt.Errorf("failed to save generated exam: %w", err)
	}

	return exam.ID, qs, nil
}

// SendExam generates (or idempotently reuses) a candidate access token,
// mirroring rims-bodao's send_exam. Blocks sending once already submitted/graded.
func (s *Service) SendExam(ctx context.Context, examID int) (string, time.Time, error) {
	exam, err := s.repo.GetExamByID(ctx, examID)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to get exam: %w", err)
	}
	if exam == nil {
		return "", time.Time{}, ErrExamNotFound
	}
	if exam.Status == StatusSubmitted || exam.Status == StatusGraded {
		return "", time.Time{}, ErrExamAlreadySubmitted
	}

	now := time.Now()
	reusable := exam.AccessToken != nil && exam.TokenExpiry != nil && exam.TokenExpiry.After(now) && exam.Status == StatusSent
	if reusable {
		return *exam.AccessToken, *exam.TokenExpiry, nil
	}

	token, err := randomExamToken()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to generate token: %w", err)
	}
	expiry := now.Add(examTokenExpiry)

	if err := s.repo.SetExamToken(ctx, examID, token, expiry, StatusSent, &now); err != nil {
		return "", time.Time{}, fmt.Errorf("failed to save exam token: %w", err)
	}

	return token, expiry, nil
}

// GetPublicExamView returns the candidate-facing (answer-stripped) exam
// view, starting the timing clock on first view (client-timed, not
// server-enforced - see migration plan memory on this known limitation).
func (s *Service) GetPublicExamView(ctx context.Context, token string) (*PublicExamView, error) {
	exam, err := s.repo.GetExamByToken(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("failed to get exam by token: %w", err)
	}
	if exam == nil {
		return nil, ErrExamNotFound
	}
	if exam.TokenExpiry == nil || exam.TokenExpiry.Before(time.Now()) {
		return nil, ErrExamTokenExpired
	}

	if exam.Status == StatusSent && exam.StartedAt == nil {
		if err := s.repo.MarkExamStarted(ctx, exam.ID, time.Now()); err != nil {
			zap.L().Warn("failed to mark exam started", zap.Int("exam_id", exam.ID), zap.Error(err))
		}
	}

	candidate, err := s.repo.getCandidateInfo(ctx, exam.CandidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return nil, ErrExamNotFound
	}

	var jobTitle *string
	if exam.JobID != nil {
		if job, _ := s.repo.getJobInfo(ctx, *exam.JobID); job != nil {
			jobTitle = &job.Title
		}
	}

	var publicQS *PublicQuestionSet
	if exam.Questions != nil {
		var qs QuestionSet
		if err := json.Unmarshal([]byte(*exam.Questions), &qs); err == nil {
			publicQS = stripAnswers(&qs)
		}
	}

	return &PublicExamView{
		CandidateName:    candidate.Name,
		JobTitle:         jobTitle,
		Difficulty:       exam.Difficulty,
		Questions:        publicQS,
		TimeLimitSeconds: exam.TimeLimitSeconds,
		AlreadySubmitted: exam.SubmittedAt != nil,
		SubmittedAt:      exam.SubmittedAt,
	}, nil
}

// SubmitExam records the candidate's answers and anti-cheat signals. All
// anti-cheat fields are trusted as reported by the client, matching
// rims-bodao's behavior - not hardened in this port (see migration plan memory).
func (s *Service) SubmitExam(ctx context.Context, token string, req *SubmitExamRequest) error {
	exam, err := s.repo.GetExamByToken(ctx, token)
	if err != nil {
		return fmt.Errorf("failed to get exam by token: %w", err)
	}
	if exam == nil {
		return ErrExamNotFound
	}
	if exam.TokenExpiry == nil || exam.TokenExpiry.Before(time.Now()) {
		return ErrExamTokenExpired
	}
	if exam.SubmittedAt != nil {
		return ErrExamAlreadySubmitted
	}

	answersJSON, err := json.Marshal(req.Answers)
	if err != nil {
		return fmt.Errorf("failed to marshal answers: %w", err)
	}
	answersStr := string(answersJSON)

	var integrityStr *string
	if req.Integrity != nil {
		b, err := json.Marshal(req.Integrity)
		if err == nil {
			s := string(b)
			integrityStr = &s
		}
	}

	if err := s.repo.SubmitExam(ctx, exam.ID, answersStr, req.TimeUsedSeconds, req.AutoSubmitted,
		req.SwitchCount, req.PasteCount, req.FullscreenExits, integrityStr); err != nil {
		return fmt.Errorf("failed to submit exam: %w", err)
	}

	return nil
}

// GradeExamStream grades a submitted exam via streaming AI chat completion,
// mirroring rims-bodao's grade_exam SSE event sequence.
func (s *Service) GradeExamStream(ctx context.Context, examID int, onChunk func(text string)) (*GradeResult, error) {
	if s.ai == nil || !s.ai.Configured() {
		return nil, ErrExamAIRequired
	}

	exam, err := s.repo.GetExamByID(ctx, examID)
	if err != nil {
		return nil, fmt.Errorf("failed to get exam: %w", err)
	}
	if exam == nil {
		return nil, ErrExamNotFound
	}
	if exam.Status != StatusSubmitted && exam.Status != StatusGraded {
		return nil, ErrExamNotGradable
	}
	if exam.Questions == nil || exam.Answers == nil {
		return nil, errors.New("exam is missing questions or answers")
	}

	var jobTitle, jdText string
	if exam.JobID != nil {
		if job, _ := s.repo.getJobInfo(ctx, *exam.JobID); job != nil {
			jobTitle = job.Title
			var parts []string
			if job.Responsibilities != nil {
				parts = append(parts, *job.Responsibilities)
			}
			if job.Requirements != nil {
				parts = append(parts, *job.Requirements)
			}
			jdText = strings.Join(parts, "\n")
		}
	}

	userPrompt := buildExamGradeUserPrompt(*exam.Questions, *exam.Answers, jdText, jobTitle)

	var accumulated strings.Builder
	err = s.ai.ChatStream(ctx, "exam_grade", examGradeSystemPrompt, userPrompt, 0.3, func(chunk string) {
		accumulated.WriteString(chunk)
		onChunk(chunk)
	})
	if err != nil {
		return nil, fmt.Errorf("exam grading stream failed: %w", err)
	}

	var result GradeResult
	if err := json.Unmarshal([]byte(extractJSONObject(accumulated.String())), &result); err != nil {
		return nil, fmt.Errorf("failed to parse grade result: %w", err)
	}
	result.Recommendation = normalizeRecommendation(result.Recommendation)

	resultJSON, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal grade result: %w", err)
	}

	if err := s.repo.SaveGradeResult(ctx, examID, string(resultJSON), result.TotalScore, result.Recommendation); err != nil {
		return nil, fmt.Errorf("failed to save grade result: %w", err)
	}

	return &result, nil
}

func (s *Service) ListExamsByCandidate(ctx context.Context, candidateID int) ([]*WrittenExam, error) {
	return s.repo.ListExamsByCandidate(ctx, candidateID)
}

func (s *Service) DeleteExam(ctx context.Context, examID int) error {
	return s.repo.DeleteExam(ctx, examID)
}

// buildCandidateContext assembles a text summary of the candidate's
// structured AI resume data (rather than raw resume text, which DGT's
// recruitment module doesn't persist) to feed the exam-generation prompt.
func buildCandidateContext(c *candidateInfo) string {
	var parts []string
	if c.CurrentTitle != nil && *c.CurrentTitle != "" {
		title := *c.CurrentTitle
		if c.CurrentCompany != nil && *c.CurrentCompany != "" {
			title += "，就职于" + *c.CurrentCompany
		}
		parts = append(parts, "当前职位："+title)
	}
	if c.Experience != nil {
		parts = append(parts, fmt.Sprintf("工作年限：%d年", *c.Experience))
	}
	if c.Education != nil && *c.Education != "" {
		parts = append(parts, "学历："+*c.Education)
	}
	if c.SkillAssessment != nil && *c.SkillAssessment != "" && *c.SkillAssessment != "null" {
		parts = append(parts, "技能评估："+*c.SkillAssessment)
	}
	if c.AIParsedInfo != nil && *c.AIParsedInfo != "" && *c.AIParsedInfo != "null" {
		parts = append(parts, "AI简历评估："+*c.AIParsedInfo)
	}
	return strings.Join(parts, "\n")
}

func buildExamGenerateUserPrompt(candidateContext, jdText, jobTitle string, req *GenerateExamRequest) string {
	labels := []struct {
		key   string
		label string
		n     int
	}{
		{"single_choice", "单选题", req.SingleChoice},
		{"multiple_choice", "多选题", req.MultipleChoice},
		{"short_answer", "简答题", req.ShortAnswer},
		{"code", "代码题", req.Code},
	}
	var specLines []string
	for _, l := range labels {
		if l.n > 0 {
			specLines = append(specLines, fmt.Sprintf("- %s %d 道", l.label, l.n))
		}
	}
	specText := strings.Join(specLines, "\n")
	if specText == "" {
		specText = "- 由你按岗位合理分配 6~8 道题"
	}

	title := jobTitle
	if title == "" {
		title = "（未指定）"
	}
	jd := jdText
	if jd == "" {
		jd = "（无 JD，请基于候选人背景与岗位名称合理命题）"
	}

	return fmt.Sprintf(`# 目标岗位
%s

# 岗位描述 JD
%s

# 候选人背景
%s

# 出题要求
- 难度档位：%s
- 题型与数量：
%s

请按系统要求一次性输出整套笔试卷的 JSON。题目要扣住这位候选人的背景与岗位，"背景真实性核验"维度务必针对候选人提到的具体经历出题。`, title, jd, candidateContext, req.Difficulty, specText)
}

func buildExamGradeUserPrompt(questionsJSON, answersJSON, jdText, jobTitle string) string {
	title := jobTitle
	if title == "" {
		title = "（未指定）"
	}
	jd := jdText
	if jd == "" {
		jd = "（无）"
	}
	return fmt.Sprintf(`# 目标岗位
%s

# 岗位描述 JD
%s

# 笔试题目（含参考答案 / 评分要点）
%s

# 候选人作答（键为题目 id）
%s

请逐题判分并按系统要求输出 JSON。per_question 必须覆盖全部题目。`, title, jd, questionsJSON, answersJSON)
}

// questionSetRaw mirrors the loosely-typed AI response shape before
// normalization (answer/scoring_points may be absent depending on question
// type, and IDs/scores may need defaulting).
type questionSetRaw struct {
	DurationMinutes int `json:"duration_minutes"`
	TotalScore      int `json:"total_score"`
	Questions       []struct {
		ID            int      `json:"id"`
		Type          string   `json:"type"`
		Dimension     string   `json:"dimension"`
		Question      string   `json:"question"`
		Options       []string `json:"options"`
		Answer        any      `json:"answer"`
		ScoringPoints string   `json:"scoring_points"`
		Language      string   `json:"language"`
		Score         int      `json:"score"`
	} `json:"questions"`
}

var validQuestionTypes = map[string]struct{}{
	QuestionSingleChoice: {}, QuestionMultipleChoice: {}, QuestionShortAnswer: {}, QuestionCode: {},
}

// normalizeQuestionSet mirrors rims-bodao's _normalize_exam_questions:
// defaults missing IDs to position index, falls back invalid types to
// short_answer, drops questions with empty text, and defaults total_score to
// the sum of question scores (or 100) if not provided.
func normalizeQuestionSet(raw *questionSetRaw) *QuestionSet {
	qs := &QuestionSet{DurationMinutes: raw.DurationMinutes}

	sum := 0
	for i, q := range raw.Questions {
		text := strings.TrimSpace(q.Question)
		if text == "" {
			continue
		}
		qtype := q.Type
		if _, ok := validQuestionTypes[qtype]; !ok {
			qtype = QuestionShortAnswer
		}
		id := q.ID
		if id == 0 {
			id = i + 1
		}
		dimension := q.Dimension
		if dimension == "" {
			dimension = "岗位核心技能"
		}

		item := Question{
			ID: id, Type: qtype, Dimension: dimension, Question: text, Score: q.Score,
		}
		if qtype == QuestionSingleChoice || qtype == QuestionMultipleChoice {
			item.Options = q.Options
			item.Answer = q.Answer
		}
		if qtype == QuestionShortAnswer || qtype == QuestionCode {
			item.ScoringPoints = q.ScoringPoints
		}
		if qtype == QuestionCode {
			item.Language = q.Language
			if item.Language == "" {
				item.Language = "text"
			}
		}

		qs.Questions = append(qs.Questions, item)
		sum += q.Score
	}

	qs.TotalScore = raw.TotalScore
	if qs.TotalScore == 0 {
		if sum > 0 {
			qs.TotalScore = sum
		} else {
			qs.TotalScore = 100
		}
	}

	return qs
}

// stripAnswers builds the candidate-facing view, omitting answer/scoring_points.
func stripAnswers(qs *QuestionSet) *PublicQuestionSet {
	out := &PublicQuestionSet{DurationMinutes: qs.DurationMinutes, TotalScore: qs.TotalScore}
	for _, q := range qs.Questions {
		item := PublicQuestion{ID: q.ID, Type: q.Type, Dimension: q.Dimension, Question: q.Question, Score: q.Score}
		if q.Type == QuestionSingleChoice || q.Type == QuestionMultipleChoice {
			item.Options = q.Options
		}
		if q.Type == QuestionCode {
			item.Language = q.Language
		}
		out.Questions = append(out.Questions, item)
	}
	return out
}

func normalizeRecommendation(rec string) string {
	switch rec {
	case RecommendationHire, RecommendationCaution, RecommendationReject:
		return rec
	default:
		return RecommendationCaution
	}
}

var jsonObjectRe = regexp.MustCompile(`(?s)\{.*\}`)

// extractJSONObject strips any markdown code fences or leading/trailing
// commentary the model may have added around the JSON payload.
func extractJSONObject(content string) string {
	if m := jsonObjectRe.FindString(content); m != "" {
		return m
	}
	return content
}

func randomExamToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
