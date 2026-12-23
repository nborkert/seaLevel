package web

import (
	"html/template"
	"strconv"
	"time"

	"github.com/nborkert/seaLevel/internal/chart"
	"github.com/nborkert/seaLevel/internal/finance"
)

// This file holds the glue between validated web Inputs, the finance
// engine and the chart package. The engine is the source of truth for
// every number shown; the web layer only converts, formats and arranges.

func init() {
	// Wire builders here (not in the modules literal) to avoid an
	// initialization cycle through Server methods.
	for _, m := range modules {
		switch m.ID {
		case "snapshot":
			m.build = buildSnapshot
		case "debts":
			m.build = buildDebts
		case "match":
			m.build = buildMatch
		case "invest":
			m.build = buildInvest
		case "waiting":
			m.build = buildWaiting
		case "emergency":
			m.build = buildEmergency
		case "loans":
			m.build = buildLoans
		case "baby":
			m.build = buildBaby
		}
	}
}

func cents(d float64) finance.Cents { return finance.FromDollars(d) }

func dollars(c finance.Cents) float64 { return c.Dollars() }

var webToFinanceType = map[string]finance.DebtType{
	"sl": finance.DebtStudent, "cc": finance.DebtCard, "auto": finance.DebtAuto,
	"pl": finance.DebtPersonal, "oth": finance.DebtOther,
}

func financeDebts(in *Inputs) []finance.Debt {
	out := make([]finance.Debt, 0, len(in.Debts))
	for _, d := range in.Debts {
		out = append(out, finance.Debt{
			Type: webToFinanceType[d.Type], Label: d.Name(),
			Balance: cents(d.Balance), APR: d.APR, MinPayment: cents(d.Min),
		})
	}
	return out
}

func snapshotInput(in *Inputs) finance.SnapshotInput {
	return finance.SnapshotInput{
		Salary: cents(in.Salary), TakeHome: cents(in.TakeHome), Rent: cents(in.Rent),
		OtherEssentials: cents(in.Essentials), Cash: cents(in.Cash), Invested: cents(in.Invested),
		ContributionPct: in.Contrib, MatchRatePct: in.MatchRate, MatchCapPct: in.MatchCap,
		Debts: financeDebts(in), EmergencyTargetMonths: int(in.EFMonths),
		HighInterestAPR: finance.HighInterestAPRPct,
	}
}

// maxPoints bounds chart point counts (page weight, PRD §6.1).
const maxPoints = 121

// sampleStep picks a stride so a series of n+1 monthly values yields at
// most maxPoints points. Strides are whole years once beyond 10 years so
// ticks line up with the yearly table.
func sampleStep(n int) int {
	if n <= maxPoints-1 {
		return 1
	}
	step := (n + maxPoints - 2) / (maxPoints - 1)
	if step > 1 && step < 12 && n > 240 {
		step = 12
	}
	return step
}

// monthly converts a [0]=today monthly series into chart points, optionally
// deflated to today's dollars. The last value is always included.
func monthly(vals []finance.Cents, real bool, inflation float64) []chart.Point {
	if len(vals) == 0 {
		return nil
	}
	n := len(vals) - 1
	step := sampleStep(n)
	pts := make([]chart.Point, 0, n/step+2)
	for m := 0; m <= n; m += step {
		pts = append(pts, chart.Point{X: float64(m), Y: money(vals[m], real, inflation, m)})
	}
	if n%step != 0 {
		pts = append(pts, chart.Point{X: float64(n), Y: money(vals[n], real, inflation, n)})
	}
	return pts
}

// monthlyFrom is monthly but starting at month `from`.
func monthlyFrom(vals []finance.Cents, from int) []chart.Point {
	pts := monthly(vals, false, 0)
	out := pts[:0]
	for _, p := range pts {
		if int(p.X) >= from {
			out = append(out, p)
		}
	}
	return out
}

// money returns dollars, deflated to today's dollars at month m when real.
func money(c finance.Cents, real bool, inflation float64, m int) float64 {
	if real {
		return finance.Deflate(c, inflation, m).Dollars()
	}
	return c.Dollars()
}

func last(vals []finance.Cents) finance.Cents {
	if len(vals) == 0 {
		return 0
	}
	return vals[len(vals)-1]
}

func (s *Server) dateAt(month int) string { return monthYear(s.now(), month) }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func dollarsSuffix(real bool) string {
	if real {
		return " (today's dollars)"
	}
	return ""
}

// responsiveCharts turns on chart.Responsive (phone + desktop variants,
// WEB-11) for every chart. The two variants carry distinct element ids,
// and chart.CSS shows exactly one of them via a container query.
const responsiveCharts = true

func fig(id, title string, ins Insight, svg template.HTML, t chart.Table) Figure {
	return Figure{ID: id, Title: title, Insight: ins, Charts: []Panel{{Chart: svg, Table: t}}}
}

func startOfMonth(t time.Time) (int, int) { return t.Year(), int(t.Month()) }

// adjustmentsFrom adds engine adjustments (which should be rare, since the
// web layer clamps first) as user-visible notices.
func engineNotices(res *Results, adj []finance.Adjustment) {
	for _, a := range adj {
		res.Notices = append(res.Notices, Notice{Tone: "warn", Text: a.Message})
	}
}

func pctOf(part, whole finance.Cents) float64 {
	if whole <= 0 {
		return 0
	}
	return float64(part) / float64(whole) * 100
}
