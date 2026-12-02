package service

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/currency"
)

// Money is an amount held as integer minor units of its Currency (e.g. cents
// for USD), never as a float.
type Money struct {
	Minor    int64
	Currency string
}

// String formats the amount with the currency's number of decimals, e.g.
// "60.00" for USD or "6000" for JPY.
func (m Money) String() string {
	scale := currencyScale(m.Currency)
	s := strconv.FormatInt(m.Minor, 10)
	if scale == 0 {
		return s
	}
	if pad := scale + 1 - len(s); pad > 0 {
		s = strings.Repeat("0", pad) + s
	}
	return s[:len(s)-scale] + "." + s[len(s)-scale:]
}

// withCurrency returns the same number in cur: 60.00 USD becomes 60.00 EUR
// or 60 JPY. When cur has too few decimal places to hold it, the number is
// rounded half up, but never to zero (rates are always positive), and
// rounded reports it: 60.50 USD becomes 61 JPY.
func (m Money) withCurrency(cur string) (_ Money, rounded bool) {
	from, to := currencyScale(m.Currency), currencyScale(cur)
	minor := m.Minor
	for ; from < to; from++ {
		minor *= 10
	}
	if from > to {
		div := int64(1)
		for ; from > to; from-- {
			div *= 10
		}
		rem := minor % div
		minor, rounded = minor/div, rem != 0
		if rem*2 >= div || minor == 0 {
			minor++
		}
	}
	return Money{Minor: minor, Currency: cur}, rounded
}

// over is what d comes to at m an hour, in m's Currency: m times d, with d
// to the second and not rounded. Only the amount is rounded, half up, to the
// Currency's smallest unit, as it can't be shown more finely.
func (m Money) over(d time.Duration) Money {
	product := new(big.Int).Mul(big.NewInt(m.Minor), big.NewInt(int64(d/time.Second)))
	product.Add(product, big.NewInt(1800)) // half of an hour's seconds, so it rounds half up
	product.Div(product, big.NewInt(3600))
	return Money{Minor: product.Int64(), Currency: m.Currency}
}

// ParseCurrency validates an ISO 4217 code, accepting any letter case, and
// returns it in upper case.
func ParseCurrency(code string) (string, error) {
	unit, err := currency.ParseISO(strings.TrimSpace(code))
	if err != nil {
		return "", fmt.Errorf("%w: %q is not an ISO 4217 currency code", ErrInvalidCurrency, code)
	}
	return unit.String(), nil
}

func currencyScale(code string) int {
	unit, err := currency.ParseISO(code)
	if err != nil {
		return 2
	}
	scale, _ := currency.Standard.Rounding(unit)
	return scale
}

// maxIntegerDigits keeps parsed amounts far inside int64 range.
const maxIntegerDigits = 12

// parseRate parses a positive decimal amount such as "60" or "60.5" into
// minor units of cur, which must already be a valid currency code.
func parseRate(s, cur string) (Money, error) {
	invalid := func(why string) (Money, error) {
		return Money{}, fmt.Errorf("%w: %q %s", ErrInvalidRate, s, why)
	}

	whole, frac, hasDot := strings.Cut(strings.TrimSpace(s), ".")
	if !allDigits(whole) || (hasDot && !allDigits(frac)) {
		return invalid("is not a positive decimal number")
	}
	if len(strings.TrimLeft(whole, "0")) > maxIntegerDigits {
		return invalid("is too large")
	}
	scale := currencyScale(cur)
	if len(frac) > scale {
		return invalid(fmt.Sprintf("has more than %d decimal places, the most %s allows", scale, cur))
	}

	minor, err := strconv.ParseInt(whole+frac+strings.Repeat("0", scale-len(frac)), 10, 64)
	if err != nil {
		return invalid("is not a positive decimal number")
	}
	if minor == 0 {
		return invalid("must be greater than zero")
	}
	return Money{Minor: minor, Currency: cur}, nil
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
