package settlement

import (
	"context"
	"math"
	"sort"
	"time"
)

// Why a fact cannot be priced. Any of them stops a month from being closed: the money cannot be charged to a BU
// nobody can name, and a month without a price would close at nothing and never be corrected.
const (
	ReasonNoDepartment   = "no_department"      // the month has a day no posting covers
	ReasonNoSupplyBU     = "no_supply_bu"       // the department is not under a BU
	ReasonProjectMissing = "project_missing"    // the project is gone
	ReasonProjectNoBU    = "project_without_bu" // the project's BU is gone
	ReasonNoLevel        = "no_level"           // the person has no level
	ReasonNoRate         = "no_rate"            // the level has no price in that month
)

// lineKey is what a settlement compares by and what a line is unique by: whose work, on which project, charged
// between which two BUs.
type lineKey struct {
	employeeID int
	projectID  int
	supplyBU   int
	demandBU   int
}

// charge is one fact the month charges: the pair it is charged between, the man-months, and everything a line shows.
type charge struct {
	key            lineKey
	employeeID     int
	employeeName   string
	employeeNo     string
	projectID      int
	projectName    string
	departmentID   int
	departmentName string
	supply         BU
	demand         BU
	level          string
	manmonths      float64
}

// monthPrice is a month as pricing sees it: every fact that moves money from one BU to another, the prices in effect
// on the month's first day, and the facts that cannot be placed at all.
type monthPrice struct {
	month     time.Time
	rates     map[string]float64
	charges   []charge
	anomalies []Anomaly
}

// priceMonth reads a month: every person's facts, the BU of their department and of the project, and the rate card.
// A fact whose department and project sit in the same BU is not a charge - that BU pays itself.
func (s *Service) priceMonth(ctx context.Context, month time.Time) (*monthPrice, error) {
	facts, err := s.allocation.MonthlyFacts(ctx, month)
	if err != nil {
		return nil, err
	}
	projects, departments, rates, err := s.repo.pricingData(ctx, month)
	if err != nil {
		return nil, err
	}

	label := month.Format("2006-01")
	p := &monthPrice{month: month, rates: rates, charges: make([]charge, 0), anomalies: make([]Anomaly, 0)}
	for _, f := range facts {
		manmonths := round(f.Percentage/100, 3)
		if manmonths <= 0 {
			continue
		}
		a := Anomaly{
			Month:        label,
			EmployeeID:   f.EmployeeID,
			EmployeeName: f.EmployeeName,
			EmployeeNo:   f.EmployeeNo,
			ProjectID:    f.ProjectID,
			DepartmentID: f.DepartmentID,
			ManMonths:    manmonths,
		}
		if d, ok := departments[f.DepartmentID]; ok && f.DepartmentID != 0 {
			a.DepartmentName = d.name
		}
		// the lending side is resolved before the project is looked at, so an anomaly about the project still names
		// the BU the person would have been lent from
		supply, supplyKnown := buOf(departments, f.DepartmentID)
		if supplyKnown {
			a.SupplyBUID = supply.ID
		}
		project, ok := projects[f.ProjectID]
		if !ok {
			p.anomalies = append(p.anomalies, reason(a, ReasonProjectMissing))
			continue
		}
		a.ProjectName = project.name
		demand, ok := buOf(departments, project.buID)
		if !ok {
			p.anomalies = append(p.anomalies, reason(a, ReasonProjectNoBU))
			continue
		}
		if f.DepartmentID == 0 {
			p.anomalies = append(p.anomalies, reason(a, ReasonNoDepartment))
			continue
		}
		if !supplyKnown {
			p.anomalies = append(p.anomalies, reason(a, ReasonNoSupplyBU))
			continue
		}
		if supply == demand {
			continue
		}
		if f.BaseLevel == "" {
			p.anomalies = append(p.anomalies, reason(a, ReasonNoLevel))
			continue
		}
		p.charges = append(p.charges, charge{
			key:            lineKey{employeeID: f.EmployeeID, projectID: f.ProjectID, supplyBU: supply.ID, demandBU: demand.ID},
			employeeID:     f.EmployeeID,
			employeeName:   f.EmployeeName,
			employeeNo:     f.EmployeeNo,
			projectID:      f.ProjectID,
			projectName:    project.name,
			departmentID:   f.DepartmentID,
			departmentName: a.DepartmentName,
			supply:         supply,
			demand:         demand,
			level:          f.BaseLevel,
			manmonths:      manmonths,
		})
	}

	sort.Slice(p.charges, func(i, j int) bool {
		a, b := p.charges[i], p.charges[j]
		if a.employeeName != b.employeeName {
			return a.employeeName < b.employeeName
		}
		if a.projectName != b.projectName {
			return a.projectName < b.projectName
		}
		if a.supply.ID != b.supply.ID {
			return a.supply.ID < b.supply.ID
		}
		return a.demand.ID < b.demand.ID
	})
	return p, nil
}

// buOf walks up from a department to the BU it belongs to: a department that is a BU is its own answer, and one with
// no BU above it belongs to none.
func buOf(departments map[int]deptRow, id int) (BU, bool) {
	for hops := 0; id != 0 && hops < 64; hops++ {
		d, ok := departments[id]
		if !ok {
			return BU{}, false
		}
		if d.kind == kindBU {
			return BU{ID: id, Name: d.name}, true
		}
		id = d.parentID
	}
	return BU{}, false
}

// reason stamps the reason onto the anomaly and hands it back.
func reason(a Anomaly, r string) Anomaly {
	a.Reason = r
	return a
}

// lines prices the month's charges at the rate of their level and returns what a close would write down, together
// with the charges whose level has no price in the month.
func (p *monthPrice) lines() ([]Line, []Anomaly) {
	lines := make([]Line, 0, len(p.charges))
	anomalies := make([]Anomaly, 0)
	for _, c := range p.charges {
		rate, ok := p.rates[c.level]
		if !ok {
			anomalies = append(anomalies, reason(Anomaly{
				Month:          p.month.Format("2006-01"),
				EmployeeID:     c.employeeID,
				EmployeeName:   c.employeeName,
				EmployeeNo:     c.employeeNo,
				ProjectID:      c.projectID,
				ProjectName:    c.projectName,
				DepartmentID:   c.departmentID,
				DepartmentName: c.departmentName,
				SupplyBUID:     c.supply.ID,
				ManMonths:      c.manmonths,
			}, ReasonNoRate))
			continue
		}
		lines = append(lines, Line{
			Kind:         KindRegular,
			EmployeeID:   c.employeeID,
			EmployeeName: c.employeeName,
			EmployeeNo:   c.employeeNo,
			ProjectID:    c.projectID,
			ProjectName:  c.projectName,
			SupplyBU:     c.supply,
			DemandBU:     c.demand,
			BaseLevel:    c.level,
			ManMonths:    c.manmonths,
			Rate:         rate,
			Amount:       round(c.manmonths*rate, 2),
		})
	}
	return lines, anomalies
}

// byKey indexes the charges the month makes now, which is what a close compares a closed month against.
func (p *monthPrice) byKey() map[lineKey]charge {
	out := make(map[lineKey]charge, len(p.charges))
	for _, c := range p.charges {
		out[c.key] = c
	}
	return out
}

// round keeps money and man-months at the precision their columns hold, so a value read back equals the one written.
func round(v float64, places int) float64 {
	factor := math.Pow(10, float64(places))
	return math.Round(v*factor) / factor
}
