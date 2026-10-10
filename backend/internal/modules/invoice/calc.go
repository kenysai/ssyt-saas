package invoice

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Money is held in integer minor units (cents) so that no float rounding ever reaches an
// invoice. Quantities and rates have two decimals too, held as hundredths.

// currencySymbols are the currencies an invoice can be issued in, with what is printed
// before the amount.
var currencySymbols = map[string]string{
	"USD": "US$",
	"EUR": "€",
	"CNY": "CN¥",
	"GBP": "£",
	"HKD": "HK$",
}

const defaultCurrency = "USD"

// hundredths converts a user-entered number with at most two decimals to hundredths.
func hundredths(v float64) (int64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("not a number")
	}
	scaled := v * 100
	rounded := math.Round(scaled)
	if math.Abs(scaled-rounded) > 1e-6 {
		return 0, fmt.Errorf("at most 2 decimals are allowed")
	}
	return int64(rounded), nil
}

// mulDivHalfUp returns round(a*b/div) for non-negative values, without overflowing.
func mulDivHalfUp(a, b, div int64) int64 {
	p := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	p.Add(p, big.NewInt(div/2))
	return p.Div(p, big.NewInt(div)).Int64()
}

// lineAmount is quantity x unit price in cents; quantity in hundredths, price in cents.
func lineAmount(qtyHundredths, unitCents int64) int64 {
	return mulDivHalfUp(qtyHundredths, unitCents, 100)
}

// taxAmount is the subtotal (cents) times the rate (hundredths of a percent).
func taxAmount(subtotalCents, rateHundredths int64) int64 {
	return mulDivHalfUp(subtotalCents, rateHundredths, 10000)
}

func fromCents(c int64) float64 { return float64(c) / 100 }

// formatNumber prints cents with thousands separators: 14398077 -> "143,980.77".
func formatNumber(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	whole := strconv.FormatInt(cents/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := fmt.Sprintf("%s.%02d", b.String(), cents%100)
	if neg {
		out = "-" + out
	}
	return out
}

// formatMoney prints an amount with its currency symbol: "US$143,980.77".
func formatMoney(currency string, cents int64) string {
	sym, ok := currencySymbols[currency]
	if !ok {
		sym = currency + " "
	}
	return sym + formatNumber(cents)
}

// formatPlain prints a quantity or rate without trailing zeros: 1 -> "1", 6.25 -> "6.25".
func formatPlain(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
