package workplace

import (
	"strings"
	"testing"
)

// The order is byte-wise on both texts: the same rows must come out the same on every database, whatever collation
// it was created with (an ICU or glibc one ignores the spaces of the sort key).
func TestOrderByComparesBytewise(t *testing.T) {
	got := OrderBy("w")
	for _, col := range []string{"w.sort_key", "w.name"} {
		if !strings.Contains(got, col+` COLLATE "C"`) {
			t.Errorf("OrderBy(w) = %s: %s is not compared with COLLATE \"C\"", got, col)
		}
	}
}
