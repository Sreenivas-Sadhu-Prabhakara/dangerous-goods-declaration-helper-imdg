// Package dg is the pure logic of the dangerous goods declaration helper: it
// reads UN numbers and quantities exactly, picks the regulation edition for a
// mode and a date, looks goods up in the operator's own dangerous goods list,
// decides sea or air acceptability from that list, derives the marks and
// labels, and lays out the declaration. It does no input or output.
package dg

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Milli is a quantity in thousandths of its unit: millilitres for L, grams for
// kg. Quantities are compared against per-package limits, so they are kept as
// exact integers, never binary floats.
type Milli int64

// String prints the quantity with no trailing zeros: 5000 -> "5", 2500 -> "2.5".
func (m Milli) String() string {
	neg := m < 0
	if neg {
		m = -m
	}
	whole, frac := int64(m)/1000, int64(m)%1000
	s := strconv.FormatInt(whole, 10)
	if frac != 0 {
		s += "." + strings.TrimRight(fmt.Sprintf("%03d", frac), "0")
	}
	if neg {
		s = "-" + s
	}
	return s
}

var (
	plainNumber = regexp.MustCompile(`^\d+(\.\d+)?$`)
	// Thousands grouping is accepted only when it is well formed: international
	// 100,000 or Indian 1,00,000. Anything else (1,5 / 1,00,00 / 80,50) is refused.
	intlGrouped   = regexp.MustCompile(`^\d{1,3}(,\d{3})+(\.\d+)?$`)
	indianGrouped = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}(\.\d+)?$`)
)

// ParseQuantity reads a typed quantity such as "5", "2.5", "1,000" or
// "1,00,000.25" into thousandths. It refuses negatives, more than three
// decimals (finer than a millilitre or a gram) and any comma that is not a
// well-formed thousands separator, saying what was typed.
func ParseQuantity(raw string) (Milli, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("no quantity was typed")
	}
	if strings.Contains(s, ",") {
		if !intlGrouped.MatchString(s) && !indianGrouped.MatchString(s) {
			return 0, fmt.Errorf("%q: a comma is accepted only as a thousands separator (1,000 or 1,00,000); use a point for decimals", raw)
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	if !plainNumber.MatchString(s) {
		return 0, fmt.Errorf("%q is not a quantity: type digits, with a point for decimals", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 3 {
		return 0, fmt.Errorf("%q has more than three decimals: the smallest step is 0.001 (one millilitre or one gram)", raw)
	}
	if len(whole) > 12 {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a quantity", raw)
	}
	f := int64(0)
	if frac != "" {
		f, _ = strconv.ParseInt((frac + "00")[:3], 10, 64)
	}
	return Milli(w*1000 + f), nil
}

var unPattern = regexp.MustCompile(`^(UN|ID)?(\d{4})$`)

// ParseUN normalises "un 1263", "UN1263" or "1263" to "UN1263", and "ID 8000"
// to "ID8000" (IATA's ID numbers, which exist by air only). Anything that is not
// exactly four digits with an optional prefix is refused rather than guessed:
// "126" is not UN0126.
func ParseUN(raw string) (string, error) {
	s := strings.ToUpper(strings.Join(strings.Fields(raw), ""))
	s = strings.ReplaceAll(s, "-", "")
	m := unPattern.FindStringSubmatch(s)
	if m == nil {
		return "", fmt.Errorf("%q is not a UN number: type four digits, for example UN1263 or 1263", strings.TrimSpace(raw))
	}
	prefix := m[1]
	if prefix == "" {
		prefix = "UN"
	}
	return prefix + m[2], nil
}

// fold reduces a name to letters and digits in lower case, so "Paint," and
// "PAINT" and "paint " compare equal when looking for duplicates.
func fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}
