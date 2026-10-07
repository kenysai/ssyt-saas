package employee

import "testing"

func TestPickPrimaryDept(t *testing.T) {
	cases := []struct {
		name                string
		requested, existing int
		deptIDs             []int
		want                int
	}{
		{"requested wins", 5, 3, []int{3, 5}, 5},
		{"requested not in list falls back to existing", 9, 3, []int{3, 5}, 3},
		{"nothing requested keeps existing primary", 0, 5, []int{3, 5}, 5},
		{"existing no longer in list falls back to first", 0, 7, []int{3, 5}, 3},
		{"new employee without primary gets first", 0, 0, []int{4, 8}, 4},
		{"single department becomes primary", 0, 0, []int{4}, 4},
		{"empty list has no primary", 5, 3, nil, 0},
		{"negative ids are ignored", -1, -2, []int{6}, 6},
	}
	for _, c := range cases {
		if got := pickPrimaryDept(c.requested, c.existing, c.deptIDs); got != c.want {
			t.Errorf("%s: pickPrimaryDept(%d, %d, %v) = %d, want %d", c.name, c.requested, c.existing, c.deptIDs, got, c.want)
		}
	}
}
