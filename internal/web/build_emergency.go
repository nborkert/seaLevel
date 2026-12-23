package web

import (
	"math"
	"strconv"

	"github.com/nborkert/seaLevel/internal/chart"
	"github.com/nborkert/seaLevel/internal/finance"
)

func months1(v float64) string {
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', 1, 64)
}

func buildEmergency(s *Server, in *Inputs) *Results {
	r := finance.EmergencyFund(emergencyInput(in))
	res := &Results{Scene: emergencyScene(s, r)}
	engineNotices(res, r.Adjustments)
	ei := r.Input
	target := fmtMoney(dollars(r.Target))

	switch {
	case r.Input.Essentials == 0:
		res.Tone = "info"
		res.Headline = Insight{Pre: "Enter your rent and essentials to ", Strong: "set a cushion target", Post: "."}
	case r.AlreadyReached:
		res.Tone = "good"
		res.Headline = Insight{Pre: "✓ Target reached: ", Strong: "your " + fmtMoney(dollars(ei.Savings)) + " covers " + months1(r.CoverageMonths) + " months", Post: " of essentials."}
	case r.Goal.Reached:
		res.Tone = "good"
		res.Headline = Insight{Pre: "At " + fmtMoney(dollars(ei.MonthlySaving)) + "/month you'll have your " + target + " cushion in ",
			Strong: plural(r.Goal.Months, "month", "months") + " (" + s.dateAt(r.Goal.Months) + ")", Post: "."}
	default:
		res.Tone = "warn"
		res.Headline = Insight{Pre: "", Strong: "Not reached at " + fmtMoney(dollars(ei.MonthlySaving)) + "/month", Post: ". Even a small monthly amount gets you there."}
		if ei.MonthlySaving > 0 {
			res.Headline.Post = ": the goal is more than 50 years away. Try a bigger monthly amount."
		}
	}
	goalVal, goalSub := "—", ""
	switch {
	case r.AlreadyReached:
		goalVal, goalSub = "Reached", "today"
	case r.Goal.Reached:
		goalVal, goalSub = s.dateAt(r.Goal.Months), "in "+fmtDuration(r.Goal.Months)
	default:
		goalVal = "Not reached"
	}
	res.Stats = []Stat{
		{Label: "Target", Value: target, Sub: plural(ei.TargetMonths, "month", "months") + " × " + fmtMoney(dollars(ei.Essentials))},
		{Label: "Covered now", Value: months1(r.CoverageMonths) + " months", Sub: fmtMoney(dollars(ei.Savings)) + " saved"},
		{Label: "Goal date", Value: goalVal, Sub: goalSub, Tone: map[bool]string{true: "good", false: ""}[r.AlreadyReached || r.Goal.Reached]},
	}
	if r.AlreadyReached {
		res.Notices = append(res.Notices, Notice{Tone: "good", Text: "Target reached. That's ladder step 5 done on your snapshot."})
	}
	if ei.APYPct == 0 {
		res.Notices = append(res.Notices, Notice{Tone: "info", Text: "High-yield savings accounts may pay more interest than a regular account. Try an APY above to see the difference."})
	}

	if ei.Essentials > 0 {
		res.Figures = append(res.Figures, efProgressFigure(s, r), efGaugeFigure(r), efComparisonFigure(r))
	}
	res.Method = []MethodItem{
		{"Target", "Monthly essentials (rent + other essentials) × target months."},
		{"Time to goal", "Month by month: add interest at (1 + APY)^(1/12) − 1, then your monthly saving, until the balance reaches the target. Capped at 50 years."},
		{"Covered now", "Current savings ÷ monthly essentials."},
		{"Why 3 months?", "Common guidance is 3 to 6 months, more if your income is irregular. You can pick 1 to 12."},
	}
	return res
}

func emergencyInput(in *Inputs) finance.EmergencyInput {
	return finance.EmergencyInput{
		Essentials: cents(in.Rent + in.Essentials), TargetMonths: int(in.EFMonths), Savings: cents(in.Cash),
		MonthlySaving: cents(in.MonthlySave), APYPct: in.APY,
	}
}

func efProgressFigure(s *Server, r finance.EmergencyResult) Figure {
	y, _ := startOfMonth(s.now())
	n := len(r.Balance) - 1
	end := float64(max(n, 12))
	flat := func(v float64) []chart.Point { return []chart.Point{{X: 0, Y: v}, {X: end, Y: v}} }
	c := chart.LineChart{ID: "ef-progress", Title: "Emergency fund over time", StartYear: y,
		Series: []chart.Series{
			{Name: "Your savings", Points: monthly(r.Balance, false, 0), Color: 3, Fill: true},
			{Name: "Target (" + fmtMoney(dollars(r.Target)) + ")", Points: flat(dollars(r.Target)), Color: 1, Dashed: true},
		}}
	for _, g := range r.Guides {
		if g.Months == r.Input.TargetMonths {
			continue
		}
		c.Series = append(c.Series, chart.Series{Name: plural(g.Months, "month", "months") + " of essentials", Points: flat(dollars(g.Amount)), Color: 4, Dashed: true})
	}
	if r.Goal.Reached && !r.AlreadyReached {
		c.Markers = []chart.Marker{{X: float64(r.Goal.Months), Y: dollars(r.Target), Dot: true, Label: "Goal: " + s.dateAt(r.Goal.Months)}}
	}
	ins := Insight{Pre: "You're protected from ", Strong: "", Post: "."}
	switch {
	case r.AlreadyReached:
		ins = Insight{Pre: "You're ", Strong: "already protected", Post: ". Keep it topped up."}
	case r.Goal.Reached:
		ins.Strong = s.dateAt(r.Goal.Months)
		ins.Post = ", when savings cross the target line."
	default:
		ins = Insight{Pre: "At this rate the line ", Strong: "never reaches the target", Post: "."}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-ef-progress", "Progress over time", ins, chart.Line(c), c.Table())
}

func efGaugeFigure(r finance.EmergencyResult) Figure {
	c := chart.ProgressChart{ID: "ef-gauge", Title: "Your cushion today vs. your target", Label: "Emergency fund",
		Current: dollars(r.Input.Savings), Goal: dollars(r.Target), Format: chart.Currency}
	for _, g := range r.Guides {
		if g.Amount < r.Target {
			c.Milestones = append(c.Milestones, chart.Milestone{Value: dollars(g.Amount), Label: plural(g.Months, "mo", "mo")})
		}
	}
	c.Note = months1(r.CoverageMonths) + " of " + plural(r.Input.TargetMonths, "month", "months") + " of essentials covered"
	ins := Insight{Pre: "Today your savings would cover ", Strong: months1(r.CoverageMonths) + " months", Post: " of essentials."}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-ef-gauge", "Your cushion today", ins, chart.Progress(c), c.Table())
}

func efComparisonFigure(r finance.EmergencyResult) Figure {
	var cats []string
	var vals []float64
	var notReached []string
	for _, g := range r.Comparison {
		label := fmtMoney(dollars(g.MonthlySaving)) + "/mo"
		if g.MonthlySaving == r.Input.MonthlySaving {
			label += " (you)"
		}
		cats = append(cats, label)
		if g.Reached {
			vals = append(vals, float64(g.Months))
		} else {
			vals = append(vals, 0)
			notReached = append(notReached, label)
		}
	}
	c := chart.BarChart{ID: "ef-compare", Title: "Months to your goal at different saving rates", Categories: cats,
		Series: []chart.BarSeries{{Name: "Months to goal", Values: vals, Color: 3}}, Horizontal: true, HideLegend: true, Format: chart.Number}
	ins := Insight{Pre: "A little more each month ", Strong: "shortens the wait a lot", Post: "."}
	if len(r.Comparison) >= 2 && r.Comparison[0].Reached && r.Comparison[len(r.Comparison)-1].Reached && !r.AlreadyReached {
		a, b := r.Comparison[0], r.Comparison[len(r.Comparison)-1]
		ins = Insight{Pre: "Going from " + fmtMoney(dollars(a.MonthlySaving)) + " to " + fmtMoney(dollars(b.MonthlySaving)) + " a month cuts the wait from ",
			Strong: plural(a.Months, "month", "months") + " to " + plural(b.Months, "month", "months"), Post: "."}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	f := fig("fig-ef-compare", "Saving-rate comparison", ins, chart.Bar(c), c.Table())
	if r.AlreadyReached {
		f.Note = "You've already reached the target, so every rate shows 0 months."
	}
	return f
}
