package web

import (
	"github.com/nborkert/seaLevel/internal/chart"
	"github.com/nborkert/seaLevel/internal/finance"
)

func buildMatch(s *Server, in *Inputs) *Results {
	r := finance.MatchCheck(matchInput(in))
	res := &Results{ReturnNote: true, Scene: matchScene(s, in, r)}
	engineNotices(res, r.Adjustments)
	years := r.Input.Years
	months := years * 12
	fv := money(r.FutureValueMissed, in.Real, in.Inflation, months)
	capPct := fmtPct(r.ContributeTo)

	switch {
	case r.Input.MatchRatePct == 0 || r.Now.Available == 0:
		res.Tone = "info"
		res.Headline = Insight{Pre: "Your plan, as entered, has ", Strong: "no employer match", Post: ". Check your benefits guide; many employers do match."}
	case r.FullMatch:
		res.Tone = "good"
		res.Headline = Insight{Pre: "You're getting the full match: ", Strong: fmtMoney(dollars(r.Now.Captured)) + " a year", Post: " of free money."}
	default:
		res.Tone = "warn"
		res.Headline = Insight{Pre: "You're leaving ", Strong: fmtMoney(dollars(r.Now.Missed)) + " a year (" + fmtMoney(dollars(r.MissedMonthly)) + "/mo)",
			Post: " of free money on the table. Contribute " + capPct + " to get the full match."}
	}

	res.Stats = []Stat{
		{Label: "Employer adds now", Value: fmtMoney(dollars(r.Now.Captured)) + "/yr", Sub: "of " + fmtMoney(dollars(r.Now.Available)) + " possible"},
		{Label: "Match missed", Value: fmtMoney(dollars(r.Now.Missed)) + "/yr", Sub: fmtMoney(dollars(r.MissedMonthly)) + " a month", Tone: map[bool]string{true: "good", false: "bad"}[r.FullMatch]},
	}
	if !r.FullMatch {
		res.Stats = append(res.Stats,
			Stat{Label: "Missed match after " + plural(years, "year", "years"), Value: fmtMoney(fv), Sub: "if invested at " + fmtPct(r.Input.ReturnPct) + dollarsSuffix(in.Real), Tone: "bad"},
			Stat{Label: "Cost to your take-home", Value: "≈ " + fmtMoney(dollars(r.TakeHomeChangeMonthly)) + "/mo", Sub: "to contribute " + capPct + " (est. after " + fmtPct(r.AssumedMarginalTax) + " tax)"},
		)
	}
	if r.FullMatch && r.Now.Available > 0 {
		res.Notices = append(res.Notices, Notice{Tone: "good", Text: "You're getting the full match."})
	}
	res.Notices = append(res.Notices, Notice{Tone: "info", Text: "Vesting: some employers make you stay a while before the match is fully yours. Check your plan's vesting schedule.", Glossary: "vesting", Term: "vesting"})

	res.Figures = append(res.Figures, matchBarsFigure(r))
	if !r.FullMatch && r.TotalMissed > 0 {
		res.Figures = append(res.Figures, missedGrowthFigure(s, in, r))
	}
	res.Figures = append(res.Figures, matchCurveFigure(r))

	res.Method = []MethodItem{
		{"Your contribution", "Salary × your contribution %."},
		{"Employer match", "Salary × min(your %, cap %) × match rate. Above the cap, extra contributions aren't matched."},
		{"Missed match", "(Salary × cap % × match rate − your match) ÷ 12 per month."},
		{"Growth of the missed match", "Each month's missed match is invested at the end of the month and grows at your expected return, compounded monthly: (1 + r)^(1/12) − 1."},
		{"Salary growth", "If you enter a raise, salary steps up every 12 months and the match grows with it."},
		{"Take-home cost", "(cap − your %) × salary ÷ 12 × (1 − 22%). The 22% is an assumed tax rate, so it's an estimate."},
		{"Today's dollars", "When on, future amounts are divided by (1 + inflation) for each year from now."},
	}
	return res
}

func matchInput(in *Inputs) finance.MatchInput {
	return finance.MatchInput{
		Salary: cents(in.Salary), ContributionPct: in.Contrib, MatchRatePct: in.MatchRate, MatchCapPct: in.MatchCap,
		Years: int(in.Years), ReturnPct: in.Return, SalaryGrowthPct: in.SalaryGrowth,
	}
}

func matchBarsFigure(r finance.MatchResult) Figure {
	cats := []string{"You now (" + fmtPct(r.Input.ContributionPct) + ")"}
	you := []float64{dollars(r.Now.Employee)}
	emp := []float64{dollars(r.Now.Captured)}
	if r.Input.ContributionPct != r.ContributeTo {
		cats = append(cats, "At the cap ("+fmtPct(r.ContributeTo)+")")
		you = append(you, dollars(r.AtCap.Employee))
		emp = append(emp, dollars(r.AtCap.Captured))
	}
	c := chart.BarChart{ID: "match-bars", Title: "What goes into your 401(k) each year", Categories: cats,
		Series: []chart.BarSeries{{Name: "You put in", Values: you, Color: 1}, {Name: "Employer adds", Values: emp, Color: 3}},
		Format: chart.Currency}
	var ins Insight
	switch {
	case r.Input.ContributionPct < r.ContributeTo && r.Now.Captured > 0:
		ins = Insight{Pre: "Raising your contribution to " + fmtPct(r.ContributeTo) + " takes the free money from " + fmtMoney(dollars(r.Now.Captured)) + " to ",
			Strong: fmtMoney(dollars(r.AtCap.Captured)) + " a year", Post: "."}
	case r.Input.ContributionPct < r.ContributeTo:
		ins = Insight{Pre: "Contributing " + fmtPct(r.ContributeTo) + " would unlock ", Strong: fmtMoney(dollars(r.AtCap.Captured)) + " a year", Post: " from your employer."}
	case r.Input.ContributionPct > r.ContributeTo:
		ins = Insight{Pre: "Above " + fmtPct(r.ContributeTo) + ", your extra savings still help you, but ", Strong: "the match stops growing", Post: "."}
	default:
		ins = Insight{Pre: "You're right at the cap: every dollar you can get matched, ", Strong: "you're getting", Post: "."}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-match-bars", "You vs. your employer", ins, chart.Bar(c), c.Table())
}

func missedGrowthFigure(s *Server, in *Inputs, r finance.MatchResult) Figure {
	contrib := monthly(r.MissedGrowth.Contributions, in.Real, in.Inflation)
	bal := monthly(r.MissedGrowth.Balance, in.Real, in.Inflation)
	growth := make([]chart.Point, len(bal))
	for i := range bal {
		g := bal[i].Y
		if i < len(contrib) {
			g -= contrib[i].Y
		}
		if g < 0 {
			g = 0
		}
		growth[i] = chart.Point{X: bal[i].X, Y: g}
	}
	y, _ := startOfMonth(s.now())
	months := r.Input.Years * 12
	c := chart.LineChart{ID: "missed-growth", Title: "The missed match, invested" + dollarsSuffix(in.Real), StartYear: y, Stacked: true,
		Series: []chart.Series{{Name: "Missed match", Points: contrib, Color: 1}, {Name: "Growth it would have earned", Points: growth, Color: 3}}, EndLabelTotal: true}
	fv := money(r.FutureValueMissed, in.Real, in.Inflation, months)
	ins := Insight{Pre: fmtMoney(dollars(r.MissedMonthly)) + " a month now becomes ", Strong: fmtMoney(fv),
		Post: " after " + plural(r.Input.Years, "year", "years") + ". You'd have put in " + fmtMoney(money(r.TotalMissed, false, 0, 0)) + "; growth does the rest."}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-missed", "What the missed match could grow to", ins, chart.Line(c), c.Table())
}

func matchCurveFigure(r finance.MatchResult) Figure {
	var pts []chart.Point
	for _, p := range r.Curve {
		pts = append(pts, chart.Point{X: p.ContributionPct, Y: dollars(p.MatchAnnual)})
	}
	c := chart.LineChart{ID: "match-curve", Title: "Match curve: your contribution vs. the match", X: chart.XLinear,
		XLabel: "Your contribution (% of pay)", Series: []chart.Series{{Name: "Employer match per year", Points: pts, Color: 3, Fill: true}},
		Markers:    []chart.Marker{{X: r.CurveMarker.ContributionPct, Y: dollars(r.CurveMarker.MatchAnnual), Dot: true, Label: "You: " + fmtPct(r.CurveMarker.ContributionPct)}},
		HideLegend: true}
	ins := Insight{Pre: "Every percent up to " + fmtPct(r.ContributeTo) + " is matched; ", Strong: "nothing above it is", Post: "."}
	if r.MarkerOnFlat {
		ins.Post = ". You're on the flat part, so you're getting it all."
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-curve", "Match curve", ins, chart.Line(c), c.Table())
}
