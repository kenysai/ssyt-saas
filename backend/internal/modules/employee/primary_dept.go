package employee

// pickPrimaryDept chooses the primary department for an employee's department list.
// Order of preference: the department the caller asked for, then the one that was
// already primary, then the first in the list. Returns 0 only for an empty list.
func pickPrimaryDept(requested, existing int, deptIDs []int) int {
	contains := func(id int) bool {
		if id <= 0 {
			return false
		}
		for _, d := range deptIDs {
			if d == id {
				return true
			}
		}
		return false
	}
	switch {
	case contains(requested):
		return requested
	case contains(existing):
		return existing
	case len(deptIDs) > 0:
		return deptIDs[0]
	default:
		return 0
	}
}
