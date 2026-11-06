// Package settlement prices the work one BU does for another: man-months times the monthly rate of the person's
// level. Only the rate card exists so far - the periods and the lines arrive with the closing run, which is the
// only thing that can prove their shape.
package settlement

import "time"

// RateCard is one price for one level, in effect from valid_from until the next price of that level. Rows are
// appended, never edited: a closed month keeps the rate it was closed with.
type RateCard struct {
	ID            int       `json:"id"`
	BaseLevel     string    `json:"base_level"`
	MonthlyRate   float64   `json:"monthly_rate"`
	ValidFrom     string    `json:"valid_from"`      // YYYY-MM-DD
	CreatedBy     string    `json:"created_by"`      // the user id that entered the price
	CreatedByName string    `json:"created_by_name"` // its name, "" when the user is gone
	CreatedAt     time.Time `json:"created_at"`
}

// BU is a department of kind bu, named so a line can be read without a second round trip.
type BU struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Line is one row of a closed month: a person's man-months on a project, charged from the BU of their department to
// the BU of the project. A regular line belongs to the month it is in; an adjustment carries the difference the
// closing month found in an earlier, already closed month, and names it in adjusts_month.
type Line struct {
	ID           int       `json:"id"`
	Kind         string    `json:"kind"`
	AdjustsMonth string    `json:"adjusts_month,omitempty"` // YYYY-MM, adjustment lines only
	EmployeeID   int       `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	EmployeeNo   string    `json:"employee_no"`
	ProjectID    int       `json:"project_id"`
	ProjectName  string    `json:"project_name"`
	SupplyBU     BU        `json:"supply_bu"` // the side that lent the person
	DemandBU     BU        `json:"demand_bu"` // the side that pays
	BaseLevel    string    `json:"base_level"`
	ManMonths    float64   `json:"manmonths"`
	Rate         float64   `json:"rate"`
	Amount       float64   `json:"amount"`
	CreatedAt    time.Time `json:"created_at"`
}

// Anomaly is a fact the month cannot price: nobody can say which BU pays or which BU is paid, or the month has no
// price for the level. A month with one of these cannot be closed - the fix is in the org data, not here.
type Anomaly struct {
	Month          string  `json:"month"` // YYYY-MM: a close can be stopped by an older month it adjusts
	EmployeeID     int     `json:"employee_id"`
	EmployeeName   string  `json:"employee_name"`
	EmployeeNo     string  `json:"employee_no"`
	ProjectID      int     `json:"project_id"`
	ProjectName    string  `json:"project_name"`
	DepartmentID   int     `json:"department_id"`
	DepartmentName string  `json:"department_name"`
	SupplyBUID     int     `json:"supply_bu_id"` // 0 when the department could not be placed in a BU
	Reason         string  `json:"reason"`
	ManMonths      float64 `json:"manmonths"`
}

// Months of a view.
const (
	StatusDraft  = "draft"
	StatusClosed = "closed"
)

// Kinds of a line.
const (
	KindRegular    = "regular"
	KindAdjustment = "adjustment"
)

// Why a month cannot be closed, as the view reports it.
const (
	BlockedAnomalies = "anomalies"
	BlockedOrder     = "order"
	// BlockedLaunch is a month before the feature went live: it was never priced and is not going to be.
	BlockedLaunch = "before_launch"
)

// MonthView is one month of internal settlement: closed, read back from the lines the close wrote, or still a draft,
// computed now from the assignments, the postings and the rate card.
type MonthView struct {
	Month         string     `json:"month"` // YYYY-MM
	Status        string     `json:"status"`
	ClosedBy      string     `json:"closed_by,omitempty"`
	ClosedByName  string     `json:"closed_by_name,omitempty"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
	ClosedThrough string     `json:"closed_through,omitempty"` // the latest closed month, YYYY-MM
	CanClose      bool       `json:"can_close"`
	BlockedReason string     `json:"blocked_reason,omitempty"`
	Total         float64    `json:"total"`
	Lines         []Line     `json:"lines"`
	Anomalies     []Anomaly  `json:"anomalies"`
}

// ClosedThroughView is the answer to GET /api/settlement/closed-through: the latest month that has been closed, as
// YYYY-MM, empty when none has. An edit screen dates a change with it: a change inside a closed month is allowed and
// the next close writes the difference as an adjustment.
type ClosedThroughView struct {
	ClosedThrough string `json:"closed_through"`
}

// CreateRateCardRequest is the body of POST /api/settlement/rates.
type CreateRateCardRequest struct {
	BaseLevel   string  `json:"base_level"`
	MonthlyRate float64 `json:"monthly_rate"`
	ValidFrom   string  `json:"valid_from"`
}
