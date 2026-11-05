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

// CreateRateCardRequest is the body of POST /api/settlement/rates.
type CreateRateCardRequest struct {
	BaseLevel   string  `json:"base_level"`
	MonthlyRate float64 `json:"monthly_rate"`
	ValidFrom   string  `json:"valid_from"`
}
