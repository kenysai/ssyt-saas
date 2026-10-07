package wecom

import "testing"

func TestPrimaryDepartmentIndex(t *testing.T) {
	cases := []struct {
		name string
		ids  []int
		main int
		want int
	}{
		{"main department is primary", []int{2, 7, 9}, 7, 1},
		{"main department absent falls back to first", []int{2, 7}, 99, 0},
		{"no main department falls back to first", []int{2, 7}, 0, 0},
		{"single department", []int{5}, 5, 0},
		{"empty list", nil, 5, -1},
	}
	for _, c := range cases {
		if got := primaryDepartmentIndex(c.ids, c.main); got != c.want {
			t.Errorf("%s: primaryDepartmentIndex(%v, %d) = %d, want %d", c.name, c.ids, c.main, got, c.want)
		}
	}
}
