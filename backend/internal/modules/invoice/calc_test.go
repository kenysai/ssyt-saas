package invoice

import "testing"

func TestHundredths(t *testing.T) {
	for _, tc := range []struct {
		in   float64
		want int64
		ok   bool
	}{
		{143980.77, 14398077, true},
		{19.99, 1999, true}, // 19.99*100 is 1998.9999999999998 in floating point
		{0.07, 7, true},
		{0, 0, true},
		{6.25, 625, true},
		{1.005, 0, false}, // a third decimal is refused, not silently rounded
		{0.001, 0, false},
	} {
		got, err := hundredths(tc.in)
		if (err == nil) != tc.ok || (tc.ok && got != tc.want) {
			t.Errorf("hundredths(%v) = %d, %v; want %d ok=%v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}

func TestLineAmountAndTaxRoundHalfUp(t *testing.T) {
	// 2.5 x 19.99 = 49.975 -> 49.98
	if got := lineAmount(250, 1999); got != 4998 {
		t.Errorf("lineAmount = %d, want 4998", got)
	}
	// the template's invoice: 1 x 143,980.77
	if got := lineAmount(100, 14398077); got != 14398077 {
		t.Errorf("lineAmount = %d", got)
	}
	// 6.25% of 100.00 = 6.25; 6% of 0.50 = 0.03 (0.03 exactly); 6% of 0.58 = 0.0348 -> 0.03
	if got := taxAmount(10000, 625); got != 625 {
		t.Errorf("taxAmount = %d, want 625", got)
	}
	if got := taxAmount(58, 600); got != 3 {
		t.Errorf("taxAmount(58, 6%%) = %d, want 3", got)
	}
	if got := taxAmount(14398077, 0); got != 0 {
		t.Errorf("zero tax rate must give zero tax, got %d", got)
	}
	// the biggest allowed line must not overflow
	if got := lineAmount(100_000_000, 100_000_000_000); got != 100_000_000_000_000_000 {
		t.Errorf("large lineAmount = %d", got)
	}
}

func TestFormatMoney(t *testing.T) {
	for _, tc := range []struct {
		cur   string
		cents int64
		want  string
	}{
		{"USD", 14398077, "US$143,980.77"},
		{"USD", 0, "US$0.00"},
		{"USD", 5, "US$0.05"},
		{"USD", 100000000, "US$1,000,000.00"},
		{"EUR", 123456, "€1,234.56"},
		{"XYZ", 100, "XYZ 1.00"},
	} {
		if got := formatMoney(tc.cur, tc.cents); got != tc.want {
			t.Errorf("formatMoney(%s, %d) = %q, want %q", tc.cur, tc.cents, got, tc.want)
		}
	}
	if formatPlain(1) != "1" || formatPlain(6.25) != "6.25" || formatPlain(0) != "0" {
		t.Error("formatPlain should drop trailing zeros")
	}
}
