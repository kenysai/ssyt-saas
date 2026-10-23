package recruit

import (
	"sort"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/pinyinsort"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
)

// Why an employee looks like the candidate (DuplicateMatch.Reasons).
const (
	reasonPhone             = "phone"
	reasonEmail             = "email"
	reasonNameCompany       = "name_company"
	reasonNamePinyinCompany = "name_pinyin_company"
)

const employeeStatusResigned = "resigned"

// linkSubject is the candidate side of the duplicate check. Phone is the normalised number ("" = none or the
// placeholder: nothing to compare); CompanyID is the company the employee would join.
type linkSubject struct {
	Name, Phone, Email string
	CompanyID          int
}

// linkEmployee is the employee side: a live employee as the database holds it.
type linkEmployee struct {
	ID               int
	No, Name, Status string
	Phone, Email     string
	CompanyID        int // 0 = none
}

// DuplicateMatch is a live employee that may be the candidate. Block: the employee has to be linked instead
// of a second one created (phone or email equal, and not resigned); otherwise the user may confirm "not the
// same person". The identity fields are empty when the employee is outside the requester's employee data scope
// (Visible false): then only the fact of a match is told.
type DuplicateMatch struct {
	Visible    bool     `json:"visible"`
	EmployeeID int      `json:"employee_id,omitempty"`
	EmployeeNo string   `json:"employee_no,omitempty"`
	Name       string   `json:"name,omitempty"`
	Status     string   `json:"status,omitempty"`
	Reasons    []string `json:"reasons"`
	Block      bool     `json:"block"`
}

// findDuplicates applies the deterministic rules to the live employees. A resigned employee that shares a phone or
// an email is only a "confirm" (a person may come back); the same name in the same company is always only a
// "confirm" (it is common). One employee gives one match listing every rule it hit; blocks come first.
func findDuplicates(s linkSubject, emps []linkEmployee) []DuplicateMatch {
	email := strings.ToLower(strings.TrimSpace(s.Email))
	nameKey := textkey.Key(s.Name)
	namePinyin := pinyinsort.Key(s.Name)
	var out []DuplicateMatch
	for _, e := range emps {
		var reasons []string
		contact := false
		if s.Phone != "" && NormalizePhone(e.Phone) == s.Phone {
			reasons = append(reasons, reasonPhone)
			contact = true
		}
		if email != "" && strings.ToLower(strings.TrimSpace(e.Email)) == email {
			reasons = append(reasons, reasonEmail)
			contact = true
		}
		if nameKey != "" && s.CompanyID != 0 && e.CompanyID == s.CompanyID {
			switch {
			case textkey.Key(e.Name) == nameKey:
				reasons = append(reasons, reasonNameCompany)
			case namePinyin != "" && pinyinsort.Key(e.Name) == namePinyin:
				reasons = append(reasons, reasonNamePinyinCompany)
			}
		}
		if len(reasons) == 0 {
			continue
		}
		out = append(out, DuplicateMatch{
			Visible: true, EmployeeID: e.ID, EmployeeNo: e.No, Name: e.Name, Status: e.Status,
			Reasons: reasons, Block: contact && e.Status != employeeStatusResigned,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Block != out[j].Block {
			return out[i].Block
		}
		return out[i].EmployeeID < out[j].EmployeeID
	})
	return out
}

// hasBlock reports whether a match forbids creating another employee.
func hasBlock(ms []DuplicateMatch) bool {
	for _, m := range ms {
		if m.Block {
			return true
		}
	}
	return false
}
