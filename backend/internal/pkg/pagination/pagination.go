package pagination

const (
	DefaultPageSize = 20
	MaxPageSize     = 1000
)

// Normalize clamps page to >= 1 and pageSize to [1, MaxPageSize], using
// DefaultPageSize when pageSize is not positive.
func Normalize(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = DefaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	return page, pageSize
}
