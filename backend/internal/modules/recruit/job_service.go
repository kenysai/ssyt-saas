package recruit

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	maxJobTitleLen    = 128
	maxJobDeptLen     = 64
	maxJobLocationLen = 64
	maxJobDescLen     = 20000
)

func (s *Service) requireTeam(ctx context.Context, id int) error {
	ok, err := s.repo.TeamExists(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("project_team_id", "项目组不存在")
	}
	return nil
}

func checkSalary(min, max *int) error {
	if min != nil && *min < 0 {
		return invalid("salary_min", "薪资不能为负数")
	}
	if max != nil && *max < 0 {
		return invalid("salary_max", "薪资不能为负数")
	}
	if min != nil && max != nil && *min > *max {
		return &ValidationError{Code: codeSalaryRange, Field: "salary_min", Message: "最低薪资不能高于最高薪资"}
	}
	return nil
}

// ListJobs lists vacancies with their candidate counts.
func (s *Service) ListJobs(ctx context.Context, f *JobFilter) ([]Job, error) {
	if f.Status != "" && !JobStatus(f.Status).Valid() {
		return nil, invalid("status", "无效的职位状态")
	}
	return s.repo.ListJobs(ctx, f)
}

// CreateJob creates a vacancy.
func (s *Service) CreateJob(ctx context.Context, req *CreateJobRequest) (*Job, error) {
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		return nil, ErrJobTitleRequired
	}
	if utf8.RuneCountInString(req.Title) > maxJobTitleLen {
		return nil, tooLong("title", maxJobTitleLen, "职位名称不能超过 128 个字符")
	}
	req.Department = strings.TrimSpace(req.Department)
	if utf8.RuneCountInString(req.Department) > maxJobDeptLen {
		return nil, tooLong("department", maxJobDeptLen, "部门不能超过 64 个字符")
	}
	req.BaseLocation = strings.TrimSpace(req.BaseLocation)
	if utf8.RuneCountInString(req.BaseLocation) > maxJobLocationLen {
		return nil, tooLong("base_location", maxJobLocationLen, "工作地点不能超过 64 个字符")
	}
	if utf8.RuneCountInString(req.JobDescription) > maxJobDescLen {
		return nil, tooLong("job_description", maxJobDescLen, "职位描述过长")
	}
	// The Base城市: a dictionary code or the hand-typed text, never both (they are exclusive at the database too).
	sel, _, err := selectCity(true, req.DistrictCode, &req.BaseLocation)
	if err != nil {
		return nil, err
	}
	if sel.code != nil {
		if err := s.checkDistrict(ctx, *sel.code); err != nil {
			return nil, err
		}
		req.DistrictCode = sel.code
	} else {
		req.DistrictCode = nil
	}
	if req.Status == "" {
		req.Status = JobOpen
	}
	if !req.Status.Valid() {
		return nil, invalid("status", "无效的职位状态")
	}
	headcount := 1
	if req.Headcount != nil {
		headcount = *req.Headcount
	}
	if headcount < 1 {
		return nil, invalid("headcount", "招聘人数至少为 1")
	}
	if err := checkSalary(req.SalaryMin, req.SalaryMax); err != nil {
		return nil, err
	}
	if err := s.requireTeam(ctx, req.ProjectTeamID); err != nil {
		return nil, err
	}
	id, err := s.repo.InsertJob(ctx, req, headcount)
	if err != nil {
		return nil, err
	}
	return s.repo.GetJob(ctx, id)
}

// UpdateJob changes the fields that were sent.
func (s *Service) UpdateJob(ctx context.Context, id int, req *UpdateJobRequest) (*Job, error) {
	cur, err := s.repo.GetJob(ctx, id)
	if err != nil {
		return nil, err
	}
	var sets []colVal
	if req.Title.Set {
		v, _, err := text(req.Title, "title", maxJobTitleLen)
		if err != nil {
			return nil, err
		}
		if v == "" {
			return nil, ErrJobTitleRequired
		}
		sets = append(sets, colVal{"title", v})
	}
	for _, f := range []struct {
		col string
		o   Opt[string]
		max int
	}{{"department", req.Department, maxJobDeptLen}} {
		v, ok, err := text(f.o, f.col, f.max)
		if err != nil {
			return nil, err
		}
		if ok {
			sets = append(sets, colVal{f.col, v})
		}
	}
	// The Base城市: the two channels are one field. Sending either changes both columns (a code empties the text
	// and the other way round); sending both with a value is RECRUIT_CITY_CONFLICT.
	if sel, ok, err := selectCity(req.BaseLocation.Set || req.DistrictCode.Set, req.DistrictCode.Value, req.BaseLocation.Value); err != nil {
		return nil, err
	} else if ok {
		if sel.code != nil {
			if err := s.checkDistrict(ctx, *sel.code); err != nil {
				return nil, err
			}
		} else if sel.text != nil && utf8.RuneCountInString(*sel.text) > maxJobLocationLen {
			return nil, tooLong("base_location", maxJobLocationLen, "工作地点不能超过 64 个字符")
		}
		old := citySelection{code: cur.DistrictCode}
		if cur.BaseLocation != "" {
			t := cur.BaseLocation
			old.text = &t
		}
		if !sameCity(old, sel) {
			sets = append(sets, colVal{"base_location", sel.text}, colVal{"district_code", sel.code})
		}
	}
	if req.JobDescription.Set {
		v := req.JobDescription.Or("")
		if utf8.RuneCountInString(v) > maxJobDescLen {
			return nil, tooLong("job_description", maxJobDescLen, "职位描述过长")
		}
		sets = append(sets, colVal{"job_description", v})
	}
	if req.Status.Set {
		st := req.Status.Or("")
		if !st.Valid() {
			return nil, invalid("status", "无效的职位状态")
		}
		sets = append(sets, colVal{"status", string(st)})
	}
	if req.Headcount.Set {
		if req.Headcount.Value == nil || *req.Headcount.Value < 1 {
			return nil, invalid("headcount", "招聘人数至少为 1")
		}
		sets = append(sets, colVal{"headcount", *req.Headcount.Value})
	}
	min, max := cur.SalaryMin, cur.SalaryMax
	if req.SalaryMin.Set {
		min = req.SalaryMin.Value
		sets = append(sets, colVal{"salary_min", min})
	}
	if req.SalaryMax.Set {
		max = req.SalaryMax.Value
		sets = append(sets, colVal{"salary_max", max})
	}
	if err := checkSalary(min, max); err != nil {
		return nil, err
	}
	if req.ProjectTeamID.Set {
		if req.ProjectTeamID.Value == nil {
			return nil, invalid("project_team_id", "项目组不存在")
		}
		if err := s.requireTeam(ctx, *req.ProjectTeamID.Value); err != nil {
			return nil, err
		}
		sets = append(sets, colVal{"project_team_id", *req.ProjectTeamID.Value})
	}
	if err := s.repo.UpdateJobColumns(ctx, id, sets); err != nil {
		return nil, err
	}
	return s.repo.GetJob(ctx, id)
}

// DeleteJob deletes a vacancy, following rims: it is refused (ErrJobInUse) only while live pipeline candidates
// hang on it. Candidates in the recycle bin do not block it; they lose their vacancy (job_id NULL) in the same
// transaction (talent pool candidates have none to begin with), and the interviews and exams that remember it
// lose the reference through ON DELETE SET NULL. None of this depends on the owner scope: whether a vacancy
// is in use is a fact about the vacancy.
func (s *Service) DeleteJob(ctx context.Context, id int) error {
	return s.repo.InTx(ctx, func(tx pgx.Tx) error {
		// Locking the vacancy row also holds off a candidate being put on it while we decide.
		if err := s.repo.LockJob(ctx, tx, id); err != nil {
			return err
		}
		busy, err := s.repo.JobHasPipelineCandidates(ctx, tx, id)
		if err != nil {
			return err
		}
		if busy {
			return ErrJobInUse
		}
		if err := s.repo.DetachCandidatesFromJob(ctx, tx, id); err != nil {
			return err
		}
		return s.repo.DeleteJob(ctx, tx, id)
	})
}
