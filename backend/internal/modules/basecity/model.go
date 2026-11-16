// Package basecity maintains the list of cities a company works from -- the preference behind the Base地 picker:
// which cities are offered, in what order, and how many people sit in each. A row points at the dictionary
// (districts, 000236) since migration 000241; the name it shows comes from the dictionary, and `name` is only the
// fallback of a row whose text the dictionary does not carry (a production row typed in by hand before the list was
// a preference, or an alias). Employees do not reference this list: it says what a form offers, never where somebody
// works.
package basecity

import "time"

// BaseCity is one entry of the list.
type BaseCity struct {
	ID int `json:"id"`
	// DistrictCode is the dictionary code of the city (or of the whole province: 北京, 香港), nil for a row the
	// dictionary does not know -- the text of such a row is its own name.
	DistrictCode *string `json:"district_code"`
	// Name is the dictionary's name, or the row's own text when it has no code.
	Name string `json:"name"`
	// Level is the dictionary level of the code (1 = province, 2 = city), nil without a code; ParentName is the
	// province above a city (浙江 for 杭州), nil for a province or a row without a code.
	Level      *int    `json:"level"`
	ParentName *string `json:"parent_name"`
	SortOrder  int     `json:"sort_order"`
	IsActive   bool    `json:"is_active"`
	// EmployeeCount is how many people employed today sit in this city. A province counts its cities too (浙江 counts
	// 杭州, 宁波, ...); a row without a code counts the hand-typed texts that match its name (case and spacing
	// ignored), as it did before there were codes.
	EmployeeCount int       `json:"employee_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CreateRequest is the body of POST. district_code names the city; the name is the dictionary's. sort_order nil =
// append at the end, is_active nil = true.
type CreateRequest struct {
	DistrictCode string `json:"district_code"`
	SortOrder    *int   `json:"sort_order"`
	IsActive     *bool  `json:"is_active"`
}

// UpdateRequest is the body of PUT. is_active is required; sort_order nil = unchanged. A city cannot be renamed:
// its name is the dictionary's.
type UpdateRequest struct {
	SortOrder *int  `json:"sort_order"`
	IsActive  *bool `json:"is_active"`
}

// ReorderRequest lists every live city id in the new order.
type ReorderRequest struct {
	IDs []int `json:"ids"`
}
