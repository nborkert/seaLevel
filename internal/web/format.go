package web

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// Display formatting. Money is shown in whole dollars except monthly
// payments, which show cents (PRD §5.0 "Rounding").

func safe(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func group(s string) string {
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// fmtMoney formats whole dollars: $1,234 or −$56.
func fmtMoney(v float64) string {
	v = math.Round(safe(v))
	s := "$" + group(strconv.FormatFloat(math.Abs(v), 'f', 0, 64))
	if v < 0 {
		return "−" + s
	}
	return s
}

// fmtMoneyCents formats dollars and cents: $1,234.56.
func fmtMoneyCents(v float64) string {
	v = roundCents(safe(v))
	a := math.Abs(v)
	whole := math.Floor(a)
	cents := int(math.Round((a - whole) * 100))
	if cents == 100 {
		whole++
		cents = 0
	}
	s := "$" + group(strconv.FormatFloat(whole, 'f', 0, 64)) + "." + strconv.Itoa(cents/10) + strconv.Itoa(cents%10)
	if v < 0 {
		return "−" + s
	}
	return s
}

// fmtPct formats a percent value with up to two decimals: 6.39%, 4%.
func fmtPct(v float64) string {
	v = safe(v)
	s := strconv.FormatFloat(math.Round(v*100)/100, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		s = "0"
	}
	return strings.Replace(s, "-", "−", 1) + "%"
}

// fmtPct1 formats a percent with one decimal: 35.9%.
func fmtPct1(v float64) string {
	s := strconv.FormatFloat(math.Round(safe(v)*10)/10, 'f', 1, 64)
	if s == "-0.0" {
		s = "0.0"
	}
	return strings.Replace(s, "-", "−", 1) + "%"
}

// fmtDuration formats a month count as "3 yrs 9 mos", "11 months", "1 year".
func fmtDuration(months int) string {
	if months < 0 {
		months = 0
	}
	y, m := months/12, months%12
	plural := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return strconv.Itoa(n) + " " + many
	}
	switch {
	case y == 0:
		return plural(m, "month", "months")
	case m == 0:
		return plural(y, "year", "years")
	default:
		return plural(y, "yr", "yrs") + " " + plural(m, "mo", "mos")
	}
}

// monthYear returns the "Mon YYYY" label for today's month + offset months.
func monthYear(now time.Time, offset int) string {
	t := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, offset, 0)
	return t.Format("Jan 2006")
}

// inputValue renders a number for an input's value attribute: no grouping,
// cents only when needed.
func inputValue(v float64, u unit) string {
	switch u {
	case unitInt:
		return strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	default:
		return strconv.FormatFloat(roundCents(v), 'f', -1, 64)
	}
}
