package web

import (
	"math"
	"strconv"

	"github.com/nborkert/seaLevel/internal/chart"
	"github.com/nborkert/seaLevel/internal/finance"
)

// deposits returns the total put in over a Growth series, in today's
// dollars when real is set (each month's deposit deflated by its month), so
// it can be compared with a deflated balance without mixing units.
func deposits(g finance.Growth, real bool, inflation float64) float64 {
	c := g.Contributions
	if len(c) == 0 {
		return 0
	}
	if !real {
		return last(c).Dollars()
	}
	total := c[0].Dollars() // starting balance, already "today"
	for m := 1; m < len(c); m++ {
		if d := c[m] - c[m-1]; d != 0 {
			total += finance.Deflate(d, inflation, m).Dollars()
		}
	}
	return total
}

// near reports whether two dollar amounts are equal to within a dollar.
func near(a, b float64) bool { return math.Abs(a-b) < 1 }

func buildWaiting(s *Server, in *Inputs) *Results {
	r := finance.CostOfWaiting(waitInput(in))
	res := &Results{ReturnNote: true, Scene: waitingScene(in, r)}
	engineNotices(res, r.Adjustments)
	n := r.Months
	wi := r.Input
	re, inf := in.Real, in.Inflation
	fvNow, fvLater := money(r.FVNow, re, inf, n), money(r.FVLater, re, inf, n)
	cost := fvNow - fvLater
	putNow, putLater := deposits(r.Now, re, inf), deposits(r.Later, re, inf)
	skipped := putNow - putLater // what you don't put in by waiting (same units as cost)
	wait := "Wait " + plural(wi.DelayYears, "year", "years")
	byAge := " by age " + strconv.Itoa(wi.TargetAge)
	ret := wi.ReturnPct
	unit := dollarsSuffix(re)

	switch {
	case wi.DelayYears == 0:
		res.Tone = "good"
		res.Headline = Insight{Pre: "Starting now grows to ", Strong: fmtMoney(fvNow) + byAge, Post: unit + ". No waiting, no cost."}
	case near(cost, 0):
		res.Tone = "info"
		res.Headline = Insight{Pre: "With these numbers, waiting ", Strong: "doesn't change your balance", Post: unit + "."}
	case cost < 0:
		res.Tone = "info"
		res.Headline = Insight{Pre: "At a " + fmtPct(ret) + " return, waiting leaves you ", Strong: fmtMoney(-cost) + " more" + byAge,
			Post: unit + ", because money invested longer loses value longer."}
	case near(cost, skipped):
		res.Tone = "warn"
		res.Headline = Insight{Pre: "Waiting " + plural(wi.DelayYears, "year", "years") + " costs you ", Strong: fmtMoney(cost) + byAge,
			Post: unit + ": exactly the deposits you'd skip, since nothing compounds at a " + fmtPct(ret) + " return."}
	case cost > skipped:
		res.Tone = "warn"
		res.Headline = Insight{Pre: "Waiting " + plural(wi.DelayYears, "year", "years") + " costs you ", Strong: fmtMoney(cost) + byAge,
			Post: unit + ", even though you'd put in only " + fmtMoney(skipped) + " less."}
	default:
		res.Tone = "warn"
		res.Headline = Insight{Pre: "Waiting " + plural(wi.DelayYears, "year", "years") + " costs you ", Strong: fmtMoney(cost) + byAge,
			Post: unit + ", a bit less than the " + fmtMoney(skipped) + " you'd skip, because at a " + fmtPct(ret) + " return money shrinks over time."}
	}
	res.Stats = []Stat{
		{Label: "Start now", Value: fmtMoney(fvNow), Sub: byAge[1:] + unit, Tone: "good"},
		{Label: wait, Value: fmtMoney(fvLater), Sub: byAge[1:] + unit},
		{Label: "Cost of waiting", Value: fmtMoney(cost), Tone: map[bool]string{true: "bad", false: ""}[cost >= 1]},
	}
	if wi.DelayYears > 0 && wi.Monthly > 0 {
		cu := Stat{Label: "To catch up after waiting", Value: fmtMoney(dollars(r.CatchUpMonthly)) + "/mo", Sub: "instead of " + fmtMoney(dollars(wi.Monthly)) + "/mo"}
		if !r.CatchUpPossible {
			cu.Value, cu.Sub = "Not possible", "no years left to invest"
		}
		res.Stats = append(res.Stats, cu)
	}

	// 1. Two growth curves by age, gap shaded.
	lc := chart.LineChart{ID: "wait-curves", Title: "Start now vs. " + lower(wait) + unit, StartAge: wi.CurrentAge,
		Series: []chart.Series{
			{Name: "Start now", Points: monthly(r.Now.Balance, re, inf), Color: 1, Fill: true},
			{Name: wait, Points: monthly(r.Later.Balance, re, inf), Color: 2, Dashed: true},
		}}
	if wi.DelayYears > 0 {
		lc.Gap = &chart.Gap{A: 0, B: 1, Label: "cost of waiting"}
		lc.Markers = []chart.Marker{{X: float64(wi.DelayYears * 12), Label: "Start (age " + strconv.Itoa(wi.CurrentAge+wi.DelayYears) + ")"}}
	}
	var ins1 Insight
	switch {
	case wi.DelayYears == 0:
		ins1 = Insight{Pre: "With no delay, ", Strong: "the two curves are the same", Post: "."}
	case near(cost, 0):
		ins1 = Insight{Pre: "The two curves ", Strong: "end in the same place", Post: "."}
	case ret > 0:
		ins1 = Insight{Pre: "The gap keeps widening because ", Strong: "the early years compound the longest", Post: "."}
	case ret == 0:
		ins1 = Insight{Pre: "At a 0% return nothing compounds, so ", Strong: "the gap is just the deposits you skip", Post: "."}
	default:
		ins1 = Insight{Pre: "At a negative return, ", Strong: "money invested longer shrinks longer", Post: ", so the gap stays small."}
	}
	lc.Summary, lc.Responsive = ins1.Text(), responsiveCharts
	res.Figures = append(res.Figures, fig("fig-curves", "Two growth curves", ins1, chart.Line(lc), lc.Table()))

	// 2. What you put in vs. what growth adds (same units throughout).
	res.Figures = append(res.Figures, splitFigure(wi, wait, unit, fvNow, fvLater, putNow, putLater))

	// 3. Delay small multiple.
	if len(r.DelayCurve) > 1 {
		var dc []string
		var vals []float64
		for _, p := range r.DelayCurve {
			if p.DelayYears == 0 {
				dc = append(dc, "Start now")
			} else {
				dc = append(dc, "Wait "+plural(p.DelayYears, "yr", "yrs"))
			}
			vals = append(vals, money(p.FinalBalance, re, inf, n))
		}
		dcChart := chart.BarChart{ID: "wait-delays", Title: "Balance" + byAge + " by years of delay" + unit, Categories: dc,
			Series: []chart.BarSeries{{Name: "Balance" + byAge, Values: vals, Color: 1}}, Compare: true, HideLegend: true, Horizontal: true}
		var ins3 Insight
		firstYear := vals[0] - vals[1] // DelayCurve[1] is the 1-year delay when it fits
		switch {
		case near(vals[0], vals[len(vals)-1]):
			ins3 = Insight{Pre: "With these numbers, ", Strong: "waiting doesn't change the result", Post: "."}
		case ret > 0:
			ins3 = Insight{Pre: "The cost keeps growing the longer you wait, and ", Strong: "the first year of waiting is the most expensive one", Post: "."}
			if r.DelayCurve[1].DelayYears == 1 {
				ins3.Post = ": about " + fmtMoney(firstYear) + "."
			}
		case ret == 0:
			ins3 = Insight{Pre: "At a 0% return ", Strong: "every year of waiting costs the same", Post: ": the " + fmtMoney(dollars(wi.Monthly)*12) + " you don't put in."}
		default:
			ins3 = Insight{Pre: "At a negative return, ", Strong: "each year of waiting costs less than the one before", Post: ", because invested money is losing value."}
		}
		dcChart.Summary, dcChart.Responsive = ins3.Text(), responsiveCharts
		res.Figures = append(res.Figures, fig("fig-delays", "How much each year of waiting costs", ins3, chart.Bar(dcChart), dcChart.Table()))
	}

	res.Method = []MethodItem{
		{"Start now", "Invest the monthly amount for every month from now until your stop age."},
		{"Start later", "Your starting balance still grows while you wait; contributions begin after the delay."},
		{"Growth", "Monthly rate (1 + r)^(1/12) − 1 (7% a year ≈ 0.565% a month); contributions land at the end of each month. No taxes, fees or market swings."},
		{"Catch-up amount", "The monthly amount that, started after the delay, reaches the start-now balance: (target − grown start balance) ÷ ((1 + rm)^n − 1) ÷ rm."},
		{"Today's dollars", "When on, every amount (balances and deposits) is divided by (1 + inflation) for each year from when it happens, so the numbers compare fairly."},
	}
	return res
}

func waitInput(in *Inputs) finance.WaitInput {
	return finance.WaitInput{
		Monthly: cents(in.MonthlyInvest), CurrentAge: int(in.Age), TargetAge: int(in.TargetAge),
		DelayYears: int(in.Delay), ReturnPct: in.Return, StartBalance: cents(in.Invested),
	}
}

func splitFigure(wi finance.WaitInput, wait, unit string, fvNow, fvLater, putNow, putLater float64) Figure {
	cats := []string{"Start now"}
	fv := []float64{fvNow}
	put := []float64{putNow}
	if wi.DelayYears > 0 {
		cats = append(cats, wait)
		fv = append(fv, fvLater)
		put = append(put, putLater)
	}
	losing := false
	for i := range fv {
		if fv[i] < put[i]-0.5 {
			losing = true
		}
	}
	title := "What you put in vs. what growth adds" + unit
	var c chart.BarChart
	var ins Insight
	if losing {
		// Growth is negative: show the balance itself, never a total that
		// is bigger than what you'd actually have.
		c = chart.BarChart{ID: "wait-split", Title: "What's left of your deposits" + unit, Categories: cats,
			Series: []chart.BarSeries{{Name: "Balance at the end", Values: fv, Color: 2}}, Horizontal: true, HideLegend: true}
		ins = Insight{Pre: "At a " + fmtPct(wi.ReturnPct) + " return, starting now ends with ", Strong: fmtMoney(fvNow),
			Post: ", less than the " + fmtMoney(putNow) + " you'd put in."}
		c.Summary, c.Responsive = ins.Text(), responsiveCharts
		f := fig("fig-split", "Contributions vs. growth", ins, chart.Bar(c), c.Table())
		f.Note = "Deposits: " + fmtMoney(putNow) + " (start now)"
		if wi.DelayYears > 0 {
			f.Note += ", " + fmtMoney(putLater) + " (" + lower(wait) + ")"
		}
		f.Note += ". A negative return means the balance ends below what you put in."
		return f
	}
	grow := make([]float64, len(fv))
	for i := range fv {
		grow[i] = math.Max(0, fv[i]-put[i])
	}
	c = chart.BarChart{ID: "wait-split", Title: title, Categories: cats,
		Series: []chart.BarSeries{{Name: "You put in", Values: put, Color: 4}, {Name: "Growth", Values: grow, Color: 1}}, Stacked: true, Horizontal: true}
	share := 0.0
	if fvNow > 0 {
		share = grow[0] / fvNow * 100
	}
	switch {
	case fvNow <= 0:
		ins = Insight{Pre: "With nothing invested, ", Strong: "there's nothing to grow", Post: "."}
	case share < 0.5:
		ins = Insight{Pre: "At a " + fmtPct(wi.ReturnPct) + " return, ", Strong: "the balance is just what you put in", Post: "."}
	case share >= 50:
		ins = Insight{Pre: "If you start now, ", Strong: fmtPct1(share) + " of the final balance is growth", Post: ", not deposits."}
	default:
		ins = Insight{Pre: "If you start now, growth adds ", Strong: fmtPct1(share) + " of the final balance", Post: " on top of your deposits."}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-split", "Contributions vs. growth", ins, chart.Bar(c), c.Table())
}
