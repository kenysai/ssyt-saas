package recruit

// Status is a candidate's place in the hiring pipeline. The values are the Chinese words the product shows;
// the database stores them as they are (CHECK constraint chk on candidates.current_status), the funnel
// compares them as strings, and the API sends them as they are. The frontend maps each to a translated
// label (modules/recruit/api.ts).
type Status string

const (
	StatusReview         Status = "待审"
	StatusShortlisted    Status = "待约面"
	StatusInterview      Status = "面试中"
	StatusPendingOffer   Status = "待录用"
	StatusPendingOnboard Status = "待入职"
	StatusOnboarded      Status = "已入职"
	StatusRejected       Status = "淘汰"
)

// AllStatuses is the pipeline order (the order reports list stages in).
var AllStatuses = []Status{
	StatusReview, StatusShortlisted, StatusInterview, StatusPendingOffer,
	StatusPendingOnboard, StatusOnboarded, StatusRejected,
}

// Valid reports whether s is one of the seven statuses.
func (s Status) Valid() bool {
	for _, v := range AllStatuses {
		if s == v {
			return true
		}
	}
	return false
}

// Scope says whether a candidate is in the hiring pipeline or in the talent pool.
type Scope string

const (
	ScopePipeline Scope = "pipeline"
	ScopePool     Scope = "pool"
)

// ScopeAll is the candidate list's scope parameter for both scopes at once.
const ScopeAll = "all"

// AnalysisStatus is where a candidate's AI resume analysis stands.
type AnalysisStatus string

const (
	AnalysisNone      AnalysisStatus = "none"
	AnalysisAnalyzing AnalysisStatus = "analyzing"
	AnalysisDone      AnalysisStatus = "done"
	AnalysisFailed    AnalysisStatus = "failed"
)

// JobStatus is whether a vacancy is still hiring.
type JobStatus string

const (
	JobOpen   JobStatus = "招聘中"
	JobClosed JobStatus = "已结束"
)

// Valid reports whether s is a vacancy status.
func (s JobStatus) Valid() bool { return s == JobOpen || s == JobClosed }

const (
	maxRejectionReasonLen = 64
	maxRejectionNoteLen   = 500
)
