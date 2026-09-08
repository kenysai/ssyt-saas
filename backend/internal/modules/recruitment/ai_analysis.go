package recruitment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/resumetext"
)

// AI resume scoring system prompt, ported from rims-bodao's ai_service.py
// SYSTEM_PROMPT. Kept in Chinese to match the source project's prompt
// engineering (it was tuned against DeepSeek in Chinese).
const resumeScoreSystemPrompt = `你是一位资深的技术招聘专家与人岗匹配评估官。请基于候选人的简历文本与目标职位 JD，对候选人进行严格、客观、可落地的多维度评估。

务必：
1. 必须以严格合法的 JSON 输出，禁止任何额外解释或 Markdown。
2. 先从简历提取以下候选人信息字段（无法从简历确定时填 null，不要编造）：
   - name: 候选人真实姓名（取"姓名/Name"标签后的值，或简历页首的人名）
   - phone: 候选人手机号码/联系电话，仅保留数字本身（可含 11 位手机号）
   - email: 候选人电子邮箱地址
   - current_company: 当前/最近任职公司名称
   - current_title: 当前/最近职位名称
   - expected_salary: 期望薪资（年薪或月薪的数值），简历未写明时填 null
   这些字段的值必须是干净的名称/数字本身，禁止附加任何括号说明、推断依据或解释文字（如"（简历未明确标注，依据工作内容推断）"）——不确定就填 null，不要在字段值里写理由。若简历中根本没有姓名/电话/邮箱，也必须填 null，不要用标签名（如"姓名""电话"）充当值。
3. total_score: 综合匹配度 0-100 整数，越高代表越值得面试。
4. dimensions: tech_match(技术与岗位 JD 关键技能命中)、background_match(行业经历/项目背景/学历)、stability_match(过往任职时长/跳槽频率/职业规划)，三项均为 0-100。
5. core_advantages: 列出该候选人 2~4 条最强项的核心优势，简短精炼。
6. risk_warnings: 列出 1~3 条对此岗位可能存在的硬伤或风险点（如频繁跳槽、技能错位、地域不匹配等）。
7. interview_suggestions: 列出 4-6 个面试官应当向该候选人提出的具体面试问题，必须使用编号格式，每条问题独立一行。

请确保返回结构为：
{
  "name": null,
  "phone": null,
  "email": null,
  "current_company": null,
  "current_title": null,
  "expected_salary": null,
  "total_score": 0,
  "dimensions": {"tech_match": 0, "background_match": 0, "stability_match": 0},
  "core_advantages": [],
  "risk_warnings": [],
  "interview_suggestions": ""
}`

// ResumeScore is the parsed result of an AI (or heuristic fallback) resume
// scoring pass, mirroring rims-bodao's ai_parsed_info shape. The leading
// profile fields are AI-extracted candidate data used to pre-fill the review
// form; they are absent in heuristic-fallback mode (left as zero values).
type ResumeScore struct {
	// Profile fields extracted by the model, used to pre-fill the review form.
	// Name/Phone/Email are a fallback for the regex extractor: they are only
	// trusted when the regex left the field empty AND the value passes the
	// same validation the regex path applies, so a hallucinated value never
	// clobbers a real one.
	Name           string  `json:"name,omitempty"`
	Phone          string  `json:"phone,omitempty"`
	Email          string  `json:"email,omitempty"`
	CurrentCompany string  `json:"current_company,omitempty"`
	CurrentTitle   string  `json:"current_title,omitempty"`
	ExpectedSalary float64 `json:"expected_salary,omitempty"`
	TotalScore     int     `json:"total_score"`
	Dimensions     struct {
		TechMatch       int `json:"tech_match"`
		BackgroundMatch int `json:"background_match"`
		StabilityMatch  int `json:"stability_match"`
	} `json:"dimensions"`
	CoreAdvantages       []string `json:"core_advantages"`
	RiskWarnings         []string `json:"risk_warnings"`
	InterviewSuggestions string   `json:"interview_suggestions"`
}

type WorkExperienceItem struct {
	Company     string `json:"company"`
	Title       string `json:"title"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	Description string `json:"description"`
}

type EducationInfo struct {
	HighestDegree  string `json:"highest_degree"`
	School         string `json:"school"`
	Major          string `json:"major"`
	GraduationYear string `json:"graduation_year"`
}

type ProjectItem struct {
	Name        string `json:"name"`
	Role        string `json:"role"`
	Description string `json:"description"`
}

func buildResumeScoreUserPrompt(resumeText, jdText, jobTitle string) string {
	return fmt.Sprintf(`【目标职位】%s

【职位描述 JD】
%s

【候选人简历原文】
%s

请按系统要求输出 JSON。`, jobTitle, jdText, resumeText)
}

var jdTokenRe = regexp.MustCompile(`[a-zA-Z]{2,}|[\p{Han}]{2,}`)

// fallbackResumeScore is a local heuristic scorer used when no AI provider is
// configured, ported from rims-bodao's _fallback_score. It counts how many
// JD keyword tokens appear in the resume text and derives a score from the
// hit rate, so demos still show plausible (if not real) scoring without an
// API key.
func fallbackResumeScore(resumeText, jdText string) *ResumeScore {
	text := strings.ToLower(resumeText)
	jd := strings.ToLower(jdText)

	tokenSet := map[string]struct{}{}
	for _, tok := range jdTokenRe.FindAllString(jd, -1) {
		tokenSet[tok] = struct{}{}
	}

	hit := 0
	for tok := range tokenSet {
		if tok != "" && strings.Contains(text, tok) {
			hit++
		}
	}

	base := 55 + hit*2 + randIntRange(-3, 5)
	if base > 95 {
		base = 95
	}

	clamp := func(v int) int {
		if v < 40 {
			return 40
		}
		if v > 98 {
			return 98
		}
		return v
	}

	tech := clamp(base + randIntRange(-6, 6))
	bg := clamp(base + randIntRange(-8, 4))
	stab := clamp(base + randIntRange(-10, 6))
	total := (tech + bg + stab) / 3

	score := &ResumeScore{TotalScore: total}
	score.Dimensions.TechMatch = tech
	score.Dimensions.BackgroundMatch = bg
	score.Dimensions.StabilityMatch = stab
	score.CoreAdvantages = []string{
		"简历关键词与 JD 命中度较高",
		"项目经验描述完整，可量化指标清晰",
	}
	score.RiskWarnings = []string{
		"本地启发式评分，仅供演示，请配置 DEEPSEEK_API_KEY 启用真实大模型评估",
	}
	score.InterviewSuggestions = "建议重点考察候选人在 JD 关键技术栈的实战深度，例如线上问题排查思路、高并发/数据一致性等场景；同时通过具体项目里程碑追问验证其稳定性与抗压表现。"

	return score
}

func randIntRange(min, max int) int {
	return min + rand.Intn(max-min+1)
}

// AnalyzeCandidateResume re-runs AI scoring on demand (e.g. a manual
// "re-analyze" action from the UI, or after JD/job changes). It re-reads the
// candidate's most recently uploaded resume attachment from storage rather
// than requiring the caller to re-upload.
func (s *Service) AnalyzeCandidateResume(ctx context.Context, candidateID int) (*ResumeScore, error) {
	attachments, err := s.repo.GetCandidateAttachments(ctx, candidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate attachments: %w", err)
	}

	var resumeAtt *CandidateAttachment
	for _, att := range attachments {
		if att.FileType != nil && *att.FileType == "resume" {
			resumeAtt = att
			break // GetCandidateAttachments orders by uploaded_at DESC, so first match is most recent
		}
	}
	if resumeAtt == nil || resumeAtt.StorageKey == nil {
		return nil, errors.New("candidate has no resume attachment")
	}

	f, err := s.storage.Open(*resumeAtt.StorageKey)
	if err != nil {
		return nil, fmt.Errorf("failed to open resume file: %w", err)
	}
	defer f.Close()

	fileBytes, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("failed to read resume file: %w", err)
	}

	text, err := resumetext.Extract(filepath.Ext(resumeAtt.Name), fileBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to extract resume text: %w", err)
	}

	jobID := s.mostRecentApplicationJobID(ctx, candidateID)
	return s.analyzeCandidateResumeText(ctx, candidateID, text, jobID)
}

// applyScoreFallback fills regex-extracted contact basics from the AI score
// ONLY where the regex left the field empty, and only when the AI value passes
// the same validation the regex path applies (looksLikeName / phoneRe /
// emailRe). It never clobbers a value the regex already produced, so a
// hallucinated AI field can't overwrite a real one.
func applyScoreFallback(basics *ResumeBasics, score *ResumeScore) {
	if score == nil {
		return
	}
	if basics.Name == "" {
		if n := strings.TrimSpace(score.Name); looksLikeName(n) {
			basics.Name = n
		}
	}
	if basics.Phone == "" {
		if p := normalizePhoneDigits(normalizeFullWidthDigits(score.Phone)); phoneRe.MatchString(p) {
			basics.Phone = p
		}
	}
	if basics.Email == "" {
		if e := strings.TrimSpace(score.Email); emailRe.MatchString(e) {
			basics.Email = e
		}
	}
}

// applyProfileFallback writes a candidate's name/phone/email from the regex
// basics (with AI gaps filled by applyScoreFallback), but only where the
// existing value is absent or plainly not a real value. A human-edited name or a
// valid DB phone is never clobbered, so this only repairs mis-extracted labels
// (e.g. a resume heading that was captured as the name) rather than overwriting
// real data.
func applyProfileFallback(candidate *Candidate, basics *ResumeBasics, score *ResumeScore) {
	applyScoreFallback(basics, score)
	if !looksLikeName(candidate.Name) && basics.Name != "" {
		candidate.Name = basics.Name
	}
	if !phoneRe.MatchString(candidate.Phone) && basics.Phone != "" {
		candidate.Phone = basics.Phone
	}
	if candidate.Email == nil && basics.Email != "" {
		e := basics.Email
		candidate.Email = &e
	}
}

// analyzeCandidateResumeText runs AI (or heuristic fallback) scoring against a
// candidate's resume text and the JD of the given job, then persists the
// result. jobID may be zero if the candidate has no associated job yet, in
// which case scoring runs with an empty JD.
func (s *Service) analyzeCandidateResumeText(ctx context.Context, candidateID int, resumeText string, jobID int) (*ResumeScore, error) {
	candidate, err := s.repo.GetCandidateByID(ctx, candidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return nil, errors.New("candidate not found")
	}

	var jdText, jobTitle string
	if jobID > 0 {
		job, err := s.repo.GetJobByID(ctx, jobID)
		if err != nil {
			return nil, fmt.Errorf("failed to get job: %w", err)
		}
		if job != nil {
			jobTitle = job.Title
			var jdParts []string
			if job.Responsibilities != nil {
				jdParts = append(jdParts, *job.Responsibilities)
			}
			if job.Requirements != nil {
				jdParts = append(jdParts, *job.Requirements)
			}
			jdText = strings.Join(jdParts, "\n")
		}
	}

	if err := s.repo.UpdateCandidateAnalysisStatus(ctx, candidateID, "analyzing"); err != nil {
		return nil, fmt.Errorf("failed to mark candidate analyzing: %w", err)
	}

	score := s.scoreResume(ctx, resumeText, jdText, jobTitle)

	scoreJSON, err := json.Marshal(score)
	if err != nil {
		_ = s.repo.UpdateCandidateAnalysisStatus(ctx, candidateID, "failed")
		return nil, fmt.Errorf("failed to marshal resume score: %w", err)
	}
	scoreJSONStr := string(scoreJSON)
	totalScore := score.TotalScore

	candidate.AIParsedInfo = &scoreJSONStr
	candidate.AIMatchScore = &totalScore
	candidate.AnalysisStatus = "done"

	// Fill in AI-extracted profile fields, but never clobber a value the
	// candidate record already has (e.g. a human-edited override, or a prior
	// analysis run) with a fresh AI guess.
	if candidate.CurrentCompany == nil && score.CurrentCompany != "" {
		candidate.CurrentCompany = &score.CurrentCompany
	}
	if candidate.CurrentTitle == nil && score.CurrentTitle != "" {
		candidate.CurrentTitle = &score.CurrentTitle
	}
	if candidate.ExpectedSalary == nil && score.ExpectedSalary > 0 {
		candidate.ExpectedSalary = &score.ExpectedSalary
	}

	// Extract structured sections from resume text via regex heuristics —
	// independent of AI so it works even in fallback mode.
	sections := extractResumeSections(resumeText)
	if len(sections.WorkExp) > 0 {
		if b, err := json.Marshal(sections.WorkExp); err == nil {
			v := string(b)
			candidate.WorkExperience = &v
		}
	}
	if sections.Education != nil {
		if b, err := json.Marshal(sections.Education); err == nil {
			v := string(b)
			candidate.AIEducation = &v
		}
	}
	if len(sections.Projects) > 0 {
		if b, err := json.Marshal(sections.Projects); err == nil {
			v := string(b)
			candidate.ProjectExperience = &v
		}
	}

	// Backfill name/phone/email from re-run regex on the resume text, with the
	// AI score as an empty-field fallback. This repairs fields the original
	// creation pass got wrong (e.g. a section heading captured as the name)
	// without overwriting a value that looks like real data.
	basics := ExtractResumeBasics(resumeText)
	applyProfileFallback(candidate, &basics, score)

	if err := s.repo.UpdateCandidateAIAnalysis(ctx, candidateID, candidate); err != nil {
		return nil, fmt.Errorf("failed to save resume analysis: %w", err)
	}

	return score, nil
}

// scoreResume calls the configured AI provider, falling back to the local
// heuristic scorer if no provider is configured or the AI call fails.
func (s *Service) scoreResume(ctx context.Context, resumeText, jdText, jobTitle string) *ResumeScore {
	if s.ai == nil || !s.ai.Configured() {
		return fallbackResumeScore(resumeText, jdText)
	}

	userPrompt := buildResumeScoreUserPrompt(resumeText, jdText, jobTitle)
	content, err := s.ai.Chat(ctx, "resume_score", resumeScoreSystemPrompt, userPrompt, 0.3)
	if err != nil {
		return fallbackResumeScore(resumeText, jdText)
	}

	var score ResumeScore
	if err := json.Unmarshal([]byte(extractJSONObject(content)), &score); err != nil {
		return fallbackResumeScore(resumeText, jdText)
	}

	return &score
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
