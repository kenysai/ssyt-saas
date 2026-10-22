package recruit

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// offerFields are the columns of an offer that HR edits.
type offerFields struct {
	CompanyID           int
	WorkplaceID         *int
	Position, Base      string
	ContractYears       int
	OnboardTime         string
	WorkHours           string
	SalaryText          string
	SalaryValue         *int
	SalaryStructure     string
	ProbationMonths     int
	ProbationSalaryRate int
	SocialInsuranceNote string
	Benefits            string
	OnboardDate         *time.Time // a date, at 00:00 UTC
	WorkLocation        string
	Notes               *string
}

const (
	defaultContractYears       = 3
	defaultProbationMonths     = 3
	defaultProbationSalaryRate = 80

	maxSalaryValue = 1000000

	// the years an onboard date may be in: outside them it is a typing mistake (0001-01-01 would read as overdue)
	minOnboardYear, maxOnboardYear = 2000, 2100
)

// newOfferFields is the start of a new offer: the three numbers with a default, every text empty.
func newOfferFields() offerFields {
	return offerFields{ContractYears: defaultContractYears, ProbationMonths: defaultProbationMonths, ProbationSalaryRate: defaultProbationSalaryRate}
}

var offerFieldLabels = map[string]string{
	"company_id": "签发公司", "workplace_id": "办公基地", "position": "岗位", "base": "Base 地", "contract_years": "合同年限",
	"onboard_time": "报到时间", "work_hours": "工作时间", "salary_text": "月薪说明", "salary_value": "月薪",
	"salary_structure": "薪资结构", "probation_months": "试用期", "probation_salary_rate": "试用期薪资比例",
	"social_insurance_note": "社保公积金说明", "benefits": "福利", "onboard_date": "入职日期", "work_location": "报到地址",
	"notes": "HR 备注", "reason": "原因", "note": "备注", "phone4": "手机号中间 4 位",
}

func offerLabel(field string) string {
	if l, ok := offerFieldLabels[field]; ok {
		return l
	}
	return field
}

// offerText applies a text field of the input to cur: not sent keeps cur, null clears it, otherwise the value
// trimmed and checked against max characters.
func offerText(o Opt[string], field string, max int, cur string) (string, error) {
	if !o.Set {
		return cur, nil
	}
	v := strings.TrimSpace(o.Or(""))
	if utf8.RuneCountInString(v) > max {
		return "", tooLong(field, max, fmt.Sprintf("%s不能超过 %d 个字符", offerLabel(field), max))
	}
	return v, nil
}

// offerNumber applies an integer field with a range and a default (null puts the default back).
func offerNumber(o Opt[int], field string, min, max, def, cur int) (int, error) {
	if !o.Set {
		return cur, nil
	}
	if o.Value == nil {
		return def, nil
	}
	if *o.Value < min || *o.Value > max {
		return 0, invalid(field, fmt.Sprintf("%s必须在 %d 到 %d 之间", offerLabel(field), min, max))
	}
	return *o.Value, nil
}

// applyOfferInput returns cur with the fields of in applied and checked. cur is never changed.
func applyOfferInput(cur offerFields, in *OfferInput) (offerFields, error) {
	f := cur
	var err error
	if in.CompanyID.Set {
		if in.CompanyID.Value == nil || *in.CompanyID.Value <= 0 {
			return f, ErrOfferCompanyRequired
		}
		f.CompanyID = *in.CompanyID.Value
	}
	if in.WorkplaceID.Set {
		f.WorkplaceID = nil
		if v := in.WorkplaceID.Value; v != nil {
			if *v <= 0 {
				return f, invalid("workplace_id", "办公基地不正确")
			}
			f.WorkplaceID = v
		}
	}
	texts := []struct {
		o   Opt[string]
		to  *string
		key string
		max int
	}{
		{in.Position, &f.Position, "position", 128},
		{in.Base, &f.Base, "base", 64},
		{in.OnboardTime, &f.OnboardTime, "onboard_time", 64},
		{in.WorkHours, &f.WorkHours, "work_hours", 256},
		{in.SalaryText, &f.SalaryText, "salary_text", 128},
		{in.SalaryStructure, &f.SalaryStructure, "salary_structure", 500},
		{in.SocialInsuranceNote, &f.SocialInsuranceNote, "social_insurance_note", 1000},
		{in.Benefits, &f.Benefits, "benefits", 1000},
		{in.WorkLocation, &f.WorkLocation, "work_location", 512},
	}
	for _, t := range texts {
		if *t.to, err = offerText(t.o, t.key, t.max, *t.to); err != nil {
			return f, err
		}
	}
	if f.ContractYears, err = offerNumber(in.ContractYears, "contract_years", 1, 10, defaultContractYears, f.ContractYears); err != nil {
		return f, err
	}
	if f.ProbationMonths, err = offerNumber(in.ProbationMonths, "probation_months", 0, 12, defaultProbationMonths, f.ProbationMonths); err != nil {
		return f, err
	}
	if f.ProbationSalaryRate, err = offerNumber(in.ProbationSalaryRate, "probation_salary_rate", 1, 100, defaultProbationSalaryRate, f.ProbationSalaryRate); err != nil {
		return f, err
	}
	if in.SalaryValue.Set {
		f.SalaryValue = nil
		if v := in.SalaryValue.Value; v != nil {
			if *v < 0 || *v > maxSalaryValue {
				return f, invalid("salary_value", fmt.Sprintf("月薪必须在 0 到 %d 之间", maxSalaryValue))
			}
			f.SalaryValue = v
		}
	}
	if in.OnboardDate.Set {
		f.OnboardDate = nil
		if s := strings.TrimSpace(in.OnboardDate.Or("")); s != "" {
			d, perr := time.Parse("2006-01-02", s)
			if perr != nil {
				return f, invalid("onboard_date", "入职日期格式应为 YYYY-MM-DD")
			}
			if d.Year() < minOnboardYear || d.Year() > maxOnboardYear {
				return f, invalid("onboard_date", fmt.Sprintf("入职日期必须在 %d 年到 %d 年之间", minOnboardYear, maxOnboardYear))
			}
			f.OnboardDate = &d
		}
	}
	if in.Notes.Set {
		f.Notes = nil
		v := strings.TrimSpace(in.Notes.Or(""))
		if utf8.RuneCountInString(v) > maxNoteLen {
			return f, tooLong("notes", maxNoteLen, "HR 备注不能超过 4000 个字符")
		}
		if v != "" {
			f.Notes = &v
		}
	}
	return f, nil
}
