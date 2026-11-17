package report

import "time"

// The answers of the recruitment report endpoints (/api/reports/recruitment/*). Rates are percentages with one
// decimal; a rate whose denominator is 0 is null (the screen shows a dash), except the funnel's, which is 0.
// Times are RFC 3339 (UTC), days are YYYY-MM-DD (Beijing).

// OnboardingKPI is the pending-onboarding overview's four numbers, the same as /hr/onboarding shows.
type OnboardingKPI struct {
	Overdue int `json:"overdue"`
	Within7 int `json:"within7"`
	NoDate  int `json:"no_date"`
	Total   int `json:"total"`
}

// OverviewKPI are the figures at the top of the overview.
type OverviewKPI struct {
	OpenJobs               int           `json:"open_jobs"`                // not limited by the scope: a vacancy has no owner
	RecentResumes30d       int           `json:"recent_resumes_30d"`       // stock: entered in the last 30 days, in the pipeline
	PendingInterviewSlots  int           `json:"pending_interview_slots"`  // event: interviews still to come (slots, not people)
	InterviewingCandidates int           `json:"interviewing_candidates"`  // stock
	TotalOnboarded         int           `json:"total_onboarded"`          // stock
	OffersAwaitingDecision int           `json:"offers_awaiting_decision"` // stock: offers sent and not answered
	Onboarding             OnboardingKPI `json:"onboarding"`
}

// TeamPerf is one project team of the table.
type TeamPerf struct {
	ProjectTeamID int     `json:"project_team_id"`
	ProjectTeam   string  `json:"project_team"`
	Total         int     `json:"total"`
	Onboarded     int     `json:"onboarded"`
	RatePct       float64 `json:"rate_pct"`
	AvgCycleDays  float64 `json:"avg_cycle_days"`
}

// Overview is GET /overview.
type Overview struct {
	KPI                OverviewKPI   `json:"kpi"`
	Funnel             []FunnelStage `json:"funnel"`
	StatusDistribution []StatusCount `json:"status_distribution"`
	TeamPerformance    []TeamPerf    `json:"team_performance"`
}

// HRPerfRow is one recruiter of the efficiency table.
type HRPerfRow struct {
	UserID                 string   `json:"user_id"`
	UserName               string   `json:"user_name"`
	NewResumes             int      `json:"new_resumes"`
	NewResumesPipeline     int      `json:"new_resumes_pipeline"`
	NewResumesPool         int      `json:"new_resumes_pool"`
	InterviewsScheduled    int      `json:"interviews_scheduled"`
	InterviewsPassed       int      `json:"interviews_passed"`
	InterviewsFailed       int      `json:"interviews_failed"`
	InterviewPassRatePct   *float64 `json:"interview_pass_rate_pct"`
	OffersSent             int      `json:"offers_sent"`
	Onboarded              int      `json:"onboarded"`
	ResumeToOnboardRatePct *float64 `json:"resume_to_onboard_rate_pct"`
	ActiveCandidates       int      `json:"active_candidates"`
	PendingReview          int      `json:"pending_review"`
	StaleCandidates        int      `json:"stale_candidates"`
}

// HRPerformance is GET /hr-performance.
type HRPerformance struct {
	Days                   int         `json:"days"`
	StaleDays              int         `json:"stale_days"`
	Rows                   []HRPerfRow `json:"rows"`
	TeamNewResumes         int         `json:"team_new_resumes"`
	TeamOnboarded          int         `json:"team_onboarded"`
	TeamResumeToOnboardPct *float64    `json:"team_resume_to_onboard_rate_pct"`
	TeamStaleCandidates    int         `json:"team_stale_candidates"`
	ActiveUserCount        int         `json:"active_user_count"`
}

// DayCandidate is a row of the daily report's lists: a new resume (AIScore, Source) or an interview (Interviewer,
// Round, AppointmentTime).
type DayCandidate struct {
	CandidateID     int        `json:"candidate_id"`
	Name            string     `json:"name"`
	Phone           string     `json:"phone"`
	JobTitle        *string    `json:"job_title"`
	AIScore         *int       `json:"ai_score,omitempty"`
	Source          *string    `json:"source,omitempty"`
	Interviewer     *string    `json:"interviewer,omitempty"`
	Round           *int       `json:"round,omitempty"`
	AppointmentTime *time.Time `json:"appointment_time,omitempty"`
	MeetingLink     *string    `json:"meeting_link,omitempty"`
}

// maxDayList is how many rows each list of the daily report holds; the answer says when there were more.
const maxDayList = 200

// DailyReport is GET /daily.
type DailyReport struct {
	Date                string         `json:"date"`
	NewResumes          int            `json:"new_resumes"`
	NewPipeline         int            `json:"new_pipeline"`
	NewPool             int            `json:"new_pool"`
	InterviewsHeld      int            `json:"interviews_held"` // passed + failed + no-show; pending and undecided are not held
	PendingCount        int            `json:"pending_count"`
	PassedCount         int            `json:"passed_count"`
	FailedCount         int            `json:"failed_count"`
	NoShowCount         int            `json:"no_show_count"`
	NewResumeCandidates []DayCandidate `json:"new_resume_candidates"`
	NewResumeTruncated  bool           `json:"new_resume_candidates_truncated"`
	PendingCandidates   []DayCandidate `json:"pending_candidates"`
	PendingTruncated    bool           `json:"pending_candidates_truncated"`
	NoShowCandidates    []DayCandidate `json:"no_show_candidates"`
	NoShowTruncated     bool           `json:"no_show_candidates_truncated"`
}

// TrendDay is one day of the weekly report's resume trend.
type TrendDay struct {
	Date     string `json:"date"`
	Count    int    `json:"count"`
	Pipeline int    `json:"pipeline"`
	Pool     int    `json:"pool"`
}

// InterviewBreakdown counts the held (result recorded) interviews of the week by round.
type InterviewBreakdown struct {
	Round1     int `json:"round_1"`
	Round2     int `json:"round_2"`
	Round3     int `json:"round_3"`
	Round4Plus int `json:"round_4_plus"`
}

// WeeklyReport is GET /weekly.
type WeeklyReport struct {
	WeekStart          string             `json:"week_start"`
	WeekEnd            string             `json:"week_end"`
	TotalNewResumes    int                `json:"total_new_resumes"`
	TotalNewPipeline   int                `json:"total_new_pipeline"`
	TotalNewPool       int                `json:"total_new_pool"`
	Funnel             []FunnelStage      `json:"funnel"`
	TeamPerformance    []TeamPerf         `json:"team_performance"`
	DailyResumesTrend  []TrendDay         `json:"daily_resumes_trend"`
	InterviewBreakdown InterviewBreakdown `json:"interview_breakdown"`
	Signals            []Signal           `json:"signals"`
}

// JobCycle is one vacancy's average hiring cycle of the month.
type JobCycle struct {
	JobID          int     `json:"job_id"`
	JobTitle       string  `json:"job_title"`
	ProjectTeam    string  `json:"project_team"`
	OnboardedCount int     `json:"onboarded_count"`
	AvgDays        float64 `json:"avg_days"`
}

// BucketCount is a stable bucket code and its count.
type BucketCount struct {
	Bucket string `json:"bucket"`
	Count  int    `json:"count"`
}

// MonthlyReport is GET /monthly.
type MonthlyReport struct {
	Month                  string        `json:"month"`
	TotalNewResumes        int           `json:"total_new_resumes"`
	TotalNewPipeline       int           `json:"total_new_pipeline"`
	TotalNewPool           int           `json:"total_new_pool"`
	TotalOnboarded         int           `json:"total_onboarded"`
	AvgCycleDaysByJob      []JobCycle    `json:"avg_cycle_days_by_job"`
	SalaryDistribution     []BucketCount `json:"salary_distribution"`
	ExperienceDistribution []BucketCount `json:"experience_distribution"`
	TeamPerformance        []TeamPerf    `json:"team_performance"`
	Signals                []Signal      `json:"signals"`
}

// FunnelCandidate is a row of the list behind a funnel bar.
type FunnelCandidate struct {
	CandidateID   int     `json:"candidate_id"`
	Name          string  `json:"name"`
	Phone         string  `json:"phone"`
	CurrentStatus string  `json:"current_status"`
	JobTitle      *string `json:"job_title"`
	BaseCity      string  `json:"base_city"`
	// The candidate's Base地 as the 省-市 dictionary words it ("浙江 / 杭州", or "香港" for a province); a city typed
	// by hand lives in base_city, and only one of the two is ever set. A screen shows `district_name || base_city`, and
	// `district_name_en` in English — "" for a typed city, since it is the dictionary's name alone.
	DistrictName   string `json:"district_name"`
	DistrictNameEn string `json:"district_name_en"`
}

// FunnelCandidatePage is GET /funnel-candidates.
type FunnelCandidatePage struct {
	Items    []FunnelCandidate `json:"items"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

// ---------------------------------------------------------------- the analysis tab

// CycleSegment is one stretch of the hiring cycle with its statistics.
type CycleSegment struct {
	Key string `json:"key"`
	DayStats
}

// The stretches of the hiring cycle (stable codes).
const (
	SegIntakeToInterview = "intake_to_interview"
	SegInterviewToOffer  = "interview_to_offer"
	SegOfferToAccept     = "offer_to_accept"
	SegAcceptToOnboard   = "accept_to_onboard"
)

// CycleGroup is the hiring cycle of one job or project team.
type CycleGroup struct {
	Key      string         `json:"key"` // the id of the job or team
	Label    string         `json:"label"`
	Total    DayStats       `json:"total"`
	Segments []CycleSegment `json:"segments"`
}

// TimeToHire is GET /time-to-hire.
type TimeToHire struct {
	GroupBy  string         `json:"group_by"`
	Total    DayStats       `json:"total"`
	Segments []CycleSegment `json:"segments"`
	Groups   []CycleGroup   `json:"groups"`
}

// InterviewCounts are the interviews of a window by result, with the rates worked out.
type InterviewCounts struct {
	Pass          int      `json:"pass"`
	Fail          int      `json:"fail"`
	NoShow        int      `json:"no_show"`
	Hold          int      `json:"hold"` // 待定
	Pending       int      `json:"pending"`
	PassRatePct   *float64 `json:"pass_rate_pct"`    // pass / (pass + fail)
	NoShowRatePct *float64 `json:"no_show_rate_pct"` // no-show / (pass + fail + no-show)
}

// InterviewGroup is the counts of one group (a round, a job, a team, an interviewer).
type InterviewGroup struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	InterviewCounts
}

// InterviewAnalysis is GET /interviews.
type InterviewAnalysis struct {
	GroupBy string           `json:"group_by"`
	Totals  InterviewCounts  `json:"totals"`
	Groups  []InterviewGroup `json:"groups"`
}

// OfferCounts are the offers of a window.
type OfferCounts struct {
	Sent          int      `json:"sent"`
	Accepted      int      `json:"accepted"`
	Declined      int      `json:"declined"`
	Withdrawn     int      `json:"withdrawn"`
	Awaiting      int      `json:"awaiting"` // sent and not answered, now
	AcceptRatePct *float64 `json:"acceptance_rate_pct"`
}

// OfferGroup is the offers of one job or team.
type OfferGroup struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	OfferCounts
}

// ReasonCount is a reason and how many gave it; Reason "" is "not filled".
type ReasonCount struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

// DecisionTime is how long candidates took to answer an offer, in days.
type DecisionTime struct {
	N      int     `json:"n"`
	Median float64 `json:"median"`
}

// OfferAnalysis is GET /offers.
type OfferAnalysis struct {
	GroupBy        string        `json:"group_by"`
	Totals         OfferCounts   `json:"totals"`
	DecisionDays   DecisionTime  `json:"decision_days"`
	DeclineReasons []ReasonCount `json:"decline_reasons"` // why candidates declined an offer
	RejectReasons  []ReasonCount `json:"reject_reasons"`  // why candidates were rejected (淘汰), stock
	Groups         []OfferGroup  `json:"groups"`
}

// What a row of the source table is.
const (
	SourceNamed    = "named"
	SourceUnfilled = "unfilled" // the source field was empty
	SourceOther    = "other"    // the sources beyond the first 15, together
)

// SourceRow is one channel of the source table.
type SourceRow struct {
	Source    string   `json:"source"`
	Kind      string   `json:"kind"`
	Intake    int      `json:"intake"`
	Interview int      `json:"interview"`
	Offer     int      `json:"offer"`
	Onboarded int      `json:"onboarded"`
	RatePct   *float64 `json:"rate_pct"` // onboarded / intake
}

// SourceAnalysis is GET /sources.
type SourceAnalysis struct {
	Rows       []SourceRow `json:"rows"`
	PoolIntake int         `json:"pool_intake"` // resumes entered straight into the talent pool in the window
}

// JobRow is one vacancy of the job view.
type JobRow struct {
	JobID          int           `json:"job_id"`
	Title          string        `json:"title"`
	ProjectTeamID  int           `json:"project_team_id"`
	ProjectTeam    string        `json:"project_team"`
	Status         string        `json:"status"`
	Headcount      int           `json:"headcount"`
	Onboarded      int           `json:"onboarded"`
	FillPct        float64       `json:"fill_pct"`
	OpenDays       int           `json:"open_days"`
	LastActivityAt *time.Time    `json:"last_activity_at"`
	StatusCounts   []StatusCount `json:"status_counts"` // stock: the people in each status now
	Funnel         []FunnelStage `json:"funnel"`        // the batch entered in the window
	StaleCount     int           `json:"stale_count"`
	Flags          []string      `json:"flags"`
	AttentionScore int           `json:"attention_score"`
}

// JobAnalysis is GET /jobs.
type JobAnalysis struct {
	StaleDays int      `json:"stale_days"`
	Rows      []JobRow `json:"rows"`
}
