// Package money is the only place amounts are parsed, formatted, converted or split. An amount is an int64 of minor
// units (cents) of an ISO 4217 currency: never a float. web/src/lib/money.ts does the same in the browser, on the same
// test vectors (testdata/vectors.json).
package money

import (
	"errors"
	"math/big"
	"strings"
)

// MaxAmount is the largest amount kipitspend takes, in minor units: far from int64's edge, and exact as a JSON number
// in JavaScript.
const MaxAmount = 1e13 - 1

// MaxRate is the largest exchange rate taken; RateDecimals the most decimals it may have.
const (
	MaxRate      = 1e9
	RateDecimals = 6
)

var (
	ErrAmount = errors.New("invalid amount")
	ErrRate   = errors.New("invalid rate")
)

// currencies are the currencies kipitspend takes, with their minor unit's digits (ISO 4217), where browsers' Intl
// agrees (web/src/lib/money.test.ts checks it).
// shortcut: HUF is left out (ISO 2 decimals, Intl 0); add it with a digits table of our own in money.ts if asked.
var currencies = map[string]int{
	"AED": 2, "ARS": 2, "AUD": 2, "BGN": 2, "BHD": 3, "BRL": 2, "CAD": 2, "CHF": 2, "CLP": 0, "CNY": 2,
	"CZK": 2, "DKK": 2, "EGP": 2, "EUR": 2, "GBP": 2, "GEL": 2, "HKD": 2, "ILS": 2, "INR": 2,
	"ISK": 0, "JOD": 3, "JPY": 0, "KRW": 0, "KWD": 3, "MAD": 2, "MXN": 2, "MYR": 2, "NOK": 2, "NZD": 2,
	"OMR": 3, "PEN": 2, "PHP": 2, "PLN": 2, "RON": 2, "SAR": 2, "SEK": 2, "SGD": 2, "THB": 2, "TND": 3,
	"TRY": 2, "UAH": 2, "USD": 2, "VND": 0, "XAF": 0, "XOF": 0, "XPF": 0, "ZAR": 2,
}

// Digits is the number of decimals of currency's minor unit; false for a currency kipitspend doesn't take.
func Digits(currency string) (int, bool) {
	d, ok := currencies[currency]
	return d, ok
}

// decimal splits s, trimmed, into its whole and fraction digits: ASCII digits, one "." or "," mark, nothing else.
func decimal(s string) (whole, frac string, ok bool) {
	s = strings.TrimSpace(s)
	i := strings.IndexAny(s, ".,")
	whole, frac = s, ""
	if i >= 0 {
		whole, frac = s[:i], s[i+1:]
		if frac == "" {
			return "", "", false
		}
	}
	return whole, frac, whole != "" && digitsOnly(whole) && digitsOnly(frac)
}

func digitsOnly(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Parse reads a decimal amount ("12.30", "12,3", "12") as minor units of a currency with digits decimals: at most
// digits of them, no sign, no exponent, no thousands separator, at most MaxAmount.
func Parse(s string, digits int) (int64, error) {
	whole, frac, ok := decimal(s)
	if !ok || len(frac) > digits {
		return 0, ErrAmount
	}
	n, ok := new(big.Int).SetString(whole+frac+strings.Repeat("0", digits-len(frac)), 10)
	if !ok || n.Cmp(big.NewInt(MaxAmount)) > 0 {
		return 0, ErrAmount
	}
	return n.Int64(), nil
}

// Format writes amount, minor units with digits decimals, as a plain decimal: "12.30", "1200".
func Format(amount int64, digits int) string {
	if amount < 0 {
		return "-" + Format(-amount, digits)
	}
	s := big.NewInt(amount).String()
	if digits == 0 {
		return s
	}
	if len(s) <= digits {
		s = strings.Repeat("0", digits-len(s)+1) + s
	}
	return s[:len(s)-digits] + "." + s[len(s)-digits:]
}

// ParseRate reads an exchange rate: a decimal above 0 and at most MaxRate, with at most RateDecimals decimals.
func ParseRate(s string) (*big.Rat, error) {
	whole, frac, ok := decimal(s)
	if !ok || len(frac) > RateDecimals {
		return nil, ErrRate
	}
	r, _ := new(big.Rat).SetString(whole + "." + frac + "0") // digits only: always parses
	if r.Sign() <= 0 || r.Cmp(new(big.Rat).SetInt64(MaxRate)) > 0 {
		return nil, ErrRate
	}
	return r, nil
}

// RoundRate is s, a rate as a source writes it (an exponent too), as ParseRate takes it: rounded to RateDecimals
// decimals. shortcut: a currency worth very little loses digits (1 VND is 0.000036 EUR, up to 1.4 % off): take more
// decimals here and in web/src/lib/money when that matters.
func RoundRate(s string) (string, error) {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return "", ErrRate
	}
	out := strings.TrimSuffix(strings.TrimRight(r.FloatString(RateDecimals), "0"), ".")
	_, err := ParseRate(out)
	return out, err
}

// Convert turns amount, minor units with from decimals, into minor units with to decimals at rate (one unit of the
// first currency is rate units of the second), rounded half away from zero.
func Convert(amount int64, from, to int, rate string) (int64, error) {
	r, err := ParseRate(rate)
	if err != nil {
		return 0, err
	}
	v := new(big.Rat).Mul(new(big.Rat).SetInt64(amount), r)
	v.Mul(v, new(big.Rat).SetFrac(pow10(to), pow10(from)))
	return roundHalfAway(v), nil
}

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// roundHalfAway rounds v, at least 0, to the nearest integer, halves up.
func roundHalfAway(v *big.Rat) int64 {
	// q = floor(2v) for v ≥ 0; round(v) = floor((floor(2v) + 1) / 2).
	q := new(big.Int).Quo(new(big.Int).Mul(v.Num(), big.NewInt(2)), v.Denom())
	return new(big.Int).Rsh(q.Add(q, big.NewInt(1)), 1).Int64()
}

// Split divides amount among parts by weights (at least one above 0): each part gets the floor of its exact share,
// then the minor units left go one each to the parts with a weight, in order. The parts add up to amount exactly, and
// the same call always gives the same parts.
func Split(amount int64, weights []int64) []int64 {
	var total int64
	for _, w := range weights {
		total += w
	}
	parts := make([]int64, len(weights))
	left := amount
	for i, w := range weights {
		parts[i] = floorMulDiv(amount, w, total)
		left -= parts[i]
	}
	for i := 0; left > 0; i = (i + 1) % len(parts) {
		if weights[i] > 0 {
			parts[i]++
			left--
		}
	}
	return parts
}

// floorMulDiv is floor(a × b / c) for non-negative values, without overflow.
func floorMulDiv(a, b, c int64) int64 {
	return new(big.Int).Quo(new(big.Int).Mul(big.NewInt(a), big.NewInt(b)), big.NewInt(c)).Int64()
}

// Bracket is a slice of an amount, up to UpTo minor units (0: no limit, the last one) from the previous bracket's, at
// BP basis points (10000 is 100 %).
type Bracket struct {
	UpTo int64 `json:"upTo"`
	BP   int64 `json:"bp"`
}

// Tiered is the part of amount its brackets give, as tax brackets do: each slice of the amount at its bracket's rate,
// the sum rounded half up. Brackets go up, the last open (UpTo 0); BP 0 to 10000, so the part is 0 to amount.
func Tiered(amount int64, brackets []Bracket) int64 {
	var sum, from int64 // sum ≤ MaxAmount × 10000: no overflow
	for _, b := range brackets {
		to := amount
		if b.UpTo > 0 {
			to = min(amount, b.UpTo)
		}
		if to > from {
			sum += (to - from) * b.BP
			from = to
		}
	}
	return (sum + 5000) / 10000
}
