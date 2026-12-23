package web

import (
	"github.com/nborkert/seaLevel/internal/chart"
	"github.com/nborkert/seaLevel/internal/finance"
)

func buildDebts(s *Server, in *Inputs) *Results {
	res := &Results{}
	if len(in.Debts) == 0 {
		res.Tone = "good"
		res.Headline = Insight{Pre: "You have ", Strong: "no debts", Post: " entered. Add one above to see a payoff plan."}
		res.Scene = debtsScene(s, finance.PlanPayoff(payoffInput(in)))
		return res
	}
	r := finance.PlanPayoff(payoffInput(in))
	res.Scene = debtsScene(s, r)
	engineNotices(res, r.Adjustments)
	debts := r.Input.Debts
	plan := r.Plan

	switch {
	case !plan.DebtFree:
		res.Tone = "warn"
		res.Headline = Insight{Pre: "Even with this plan, your debt ", Strong: "isn't paid off within 50 years", Post: ". Try a larger extra payment or raise a minimum."}
	case r.Comparable && r.MonthsSooner > 0:
		res.Tone = "good"
		res.Headline = Insight{Pre: "You'd be debt-free by " + s.dateAt(plan.DebtFreeMonth) + ", ",
			Strong: plural(r.MonthsSooner, "month", "months") + " sooner",
			Post:   ", and pay " + fmtMoney(dollars(r.InterestSaved)) + " less interest."}
	case r.Comparable:
		res.Tone = "info"
		res.Headline = Insight{Pre: "You'd be debt-free by ", Strong: s.dateAt(plan.DebtFreeMonth), Post: ", the same as paying minimums."}
	default: // plan finishes, baseline doesn't
		res.Tone = "good"
		res.Headline = Insight{Pre: "Minimums alone never finish the job. With this plan you're debt-free by ", Strong: s.dateAt(plan.DebtFreeMonth), Post: "."}
	}

	sooner := "—"
	if r.Comparable {
		sooner = fmtDuration(r.MonthsSooner)
	}
	free := "Not within 50 yrs"
	if plan.DebtFree {
		free = s.dateAt(plan.DebtFreeMonth)
	}
	res.Stats = []Stat{
		{Label: "Debt-free", Value: free, Sub: "in " + fmtDuration(plan.DebtFreeMonth), Tone: "good"},
		{Label: "Sooner than minimums", Value: sooner},
		{Label: "Interest saved", Value: fmtMoney(dollars(r.InterestSaved)), Tone: "good"},
		{Label: "Total interest (plan)", Value: fmtMoney(dollars(plan.TotalInterest))},
	}
	if plan.FirstPayoffMonth > 0 && len(plan.PayoffOrder) > 0 {
		first := debts[firstPositive(plan.PayoffOrder, debts)]
		res.Stats = append(res.Stats, Stat{Label: "First win", Value: s.dateAt(plan.FirstPayoffMonth), Sub: first.Label + " paid off"})
	}
	for i, never := range r.NeverPaysOff {
		if never && i < len(debts) {
			res.Notices = append(res.Notices, Notice{Tone: "bad",
				Text: debts[i].Label + ": this minimum never pays the debt off on its own. The plan still covers it with your extra payment and rollover."})
		}
	}
	if in.Extra == 0 {
		res.Notices = append(res.Notices, Notice{Tone: "info",
			Text: "Even with $0 extra, the plan beats paying minimums: when one debt is paid off, its minimum rolls over to the next."})
	}

	res.Figures = []Figure{
		balanceFigure(s, r),
		timelineFigure(s, r),
		interestFigure(r),
		strategyFigure(r, r.Input.Strategy),
	}
	res.Method = []MethodItem{
		{"Monthly interest", "Each month: interest = balance × APR ÷ 12, rounded to the cent, then your payment. Federal servicers use daily simple interest, so real numbers differ slightly."},
		{"Minimums only", "Each debt is paid at its own minimum, with nothing extra and no rollover."},
		{"Your plan", "Your monthly budget = all minimums + extra, and it stays the same until everything is paid. Each month every debt gets its minimum; the rest (including minimums freed up by paid-off debts) goes to one debt at a time in strategy order."},
		{"Avalanche vs. snowball", "Avalanche targets the highest APR first, which costs the least interest. Snowball targets the smallest balance first, which gives quicker wins. Ties go to the other rule, then to the order you entered."},
		{"Lump sum", "A one-time payment in the month you choose, applied in strategy order."},
	}
	return res
}

func payoffInput(in *Inputs) finance.PayoffInput {
	strat := finance.Avalanche
	if in.Snowball {
		strat = finance.Snowball
	}
	return finance.PayoffInput{
		Debts: financeDebts(in), Extra: cents(in.Extra), Strategy: strat,
		LumpSum: cents(in.Lump), LumpSumMonth: int(in.LumpMonth),
	}
}

func firstPositive(order []int, debts []finance.Debt) int {
	for _, i := range order {
		if i < len(debts) && debts[i].Balance > 0 {
			return i
		}
	}
	return order[0]
}

func balanceFigure(s *Server, r finance.PayoffResult) Figure {
	plan, base := r.Plan, r.Baseline
	y, _ := startOfMonth(s.now())
	c := chart.LineChart{ID: "balance", Title: "Your plan, debt by debt, vs. paying minimums only", StartYear: y, Stacked: true}
	// Plan: one stacked band per debt (palette slots 1–6), baseline total as
	// a dashed overlay in slot 7 so it never collides with a band.
	for i, d := range r.Input.Debts {
		if i >= len(plan.Balances) {
			break
		}
		c.Series = append(c.Series, chart.Series{Name: d.Label, Points: monthly(plan.Balances[i], false, 0), Color: i%6 + 1})
	}
	c.Series = append(c.Series, chart.Series{Name: "Minimums only (total)", Points: monthly(base.TotalBalance, false, 0), Color: 7, Dashed: true, Overlay: true})
	for i, d := range r.Input.Debts {
		if i >= len(plan.Debts) {
			break
		}
		if o := plan.Debts[i]; o.PaidOff && o.PayoffMonth > 0 && (!plan.DebtFree || o.PayoffMonth < plan.DebtFreeMonth) {
			c.Markers = append(c.Markers, chart.Marker{X: float64(o.PayoffMonth), Label: d.Label + " paid off"})
		}
	}
	if plan.DebtFree {
		c.Markers = append(c.Markers, chart.Marker{X: float64(plan.DebtFreeMonth), Label: "Debt-free " + s.dateAt(plan.DebtFreeMonth)})
	}
	var ins Insight
	switch {
	case plan.DebtFree && len(plan.PayoffOrder) > 0:
		first := r.Input.Debts[firstPositive(plan.PayoffOrder, r.Input.Debts)]
		ins = Insight{Pre: "The finish line moves to ", Strong: s.dateAt(plan.DebtFreeMonth), Post: ", and " + first.Label + " disappears first."}
	case plan.DebtFree:
		ins = Insight{Pre: "The finish line moves to ", Strong: s.dateAt(plan.DebtFreeMonth), Post: "."}
	default:
		ins = Insight{Pre: "At this pace the balance ", Strong: "doesn't reach zero", Post: " within 50 years."}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	f := fig("fig-balance", "Balance over time", ins, chart.Line(c), c.Table())
	f.Note = "Colored bands: your plan, one per debt. Dashed line: total debt if you paid only minimums."
	return f
}

func timelineFigure(s *Server, r finance.PayoffResult) Figure {
	plan, base := r.Plan, r.Baseline
	y, m := startOfMonth(s.now())
	c := chart.TimelineChart{ID: "payoff-timeline", Title: "Your payoff timeline", StartYear: y, StartMonth: m}
	c.Events = append(c.Events, chart.Event{Month: 0, Label: "Today", Detail: fmtMoney(dollars(plan.TotalBalance[0])) + " of debt", Color: 8})
	for _, i := range plan.PayoffOrder {
		if i >= len(r.Input.Debts) || i >= len(plan.Debts) || r.Input.Debts[i].Balance == 0 {
			continue
		}
		o := plan.Debts[i]
		if o.PayoffMonth == plan.DebtFreeMonth && plan.DebtFree {
			continue // shown as the debt-free event
		}
		c.Events = append(c.Events, chart.Event{Month: float64(o.PayoffMonth), Label: r.Input.Debts[i].Label + " paid off",
			Detail: fmtMoney(dollars(o.InterestPaid)) + " interest paid", Color: i%7 + 1})
	}
	if plan.DebtFree {
		detail := "All debts paid"
		if r.Comparable && r.MonthsSooner > 0 {
			detail = plural(r.MonthsSooner, "month", "months") + " sooner than minimums only"
		}
		c.Events = append(c.Events, chart.Event{Month: float64(plan.DebtFreeMonth), Label: "Debt-free!", Detail: detail, Color: 3})
	}
	if base.DebtFree && (!plan.DebtFree || base.DebtFreeMonth > plan.DebtFreeMonth) {
		c.Events = append(c.Events, chart.Event{Month: float64(base.DebtFreeMonth), Label: "Minimums only: debt-free", Detail: "if you paid only minimums", Color: 8})
	}
	ins := Insight{Pre: "Every extra dollar buys time: ", Strong: "", Post: ""}
	switch {
	case r.Comparable && r.MonthsSooner > 0:
		ins.Strong = plural(r.MonthsSooner, "month", "months") + " sooner"
		ins.Post = " than paying only minimums."
	case plan.DebtFree:
		ins = Insight{Pre: "You cross the finish line in ", Strong: s.dateAt(plan.DebtFreeMonth), Post: "."}
	default:
		ins = Insight{Pre: "No finish line yet: ", Strong: "raise the extra payment", Post: " to see one."}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-timeline", "Debt-free date", ins, chart.Timeline(c), c.Table())
}

func interestFigure(r finance.PayoffResult) Figure {
	c := chart.BarChart{ID: "interest", Title: "Total interest: minimums only vs. your plan",
		Categories: []string{"Minimums only", "Your plan"},
		Series:     []chart.BarSeries{{Name: "Interest paid", Values: []float64{dollars(r.Baseline.TotalInterest), dollars(r.Plan.TotalInterest)}, Color: 2}},
		Horizontal: true, Compare: true, HideLegend: true}
	ins := Insight{Pre: "Paying slowly costs money: your plan saves ", Strong: fmtMoney(dollars(r.InterestSaved)), Post: " in interest."}
	if !r.Baseline.DebtFree {
		ins.Post = " in interest, and more, since minimums alone never finish (we stop counting at 50 years)."
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-interest", "Interest comparison", ins, chart.Bar(c), c.Table())
}

func strategyFigure(r finance.PayoffResult, chosen finance.Strategy) Figure {
	av, sb := r.Plan, r.Alternate
	if chosen == finance.Snowball {
		av, sb = r.Alternate, r.Plan
	}
	cats := []string{"Avalanche (highest APR first)", "Snowball (smallest balance first)"}
	ci := chart.BarChart{ID: "strat-interest", Title: "Total interest by strategy", Categories: cats,
		Series:     []chart.BarSeries{{Name: "Total interest", Values: []float64{dollars(av.TotalInterest), dollars(sb.TotalInterest)}, Color: 2}},
		Horizontal: true, Compare: true, HideLegend: true}
	cf := chart.BarChart{ID: "strat-first", Title: "Months until your first debt is paid off", Categories: cats,
		Series:     []chart.BarSeries{{Name: "Months to first payoff", Values: []float64{float64(av.FirstPayoffMonth), float64(sb.FirstPayoffMonth)}, Color: 3}},
		Horizontal: true, Compare: true, HideLegend: true, Format: chart.Number}
	diff := sb.TotalInterest - av.TotalInterest
	var ins Insight
	switch {
	case diff > 0 && sb.FirstPayoffMonth < av.FirstPayoffMonth:
		ins = Insight{Pre: "Avalanche saves ", Strong: fmtMoney(dollars(diff)) + " in interest",
			Post: "; snowball gets your first debt paid off " + plural(av.FirstPayoffMonth-sb.FirstPayoffMonth, "month", "months") + " sooner."}
	case diff > 0:
		ins = Insight{Pre: "Avalanche saves ", Strong: fmtMoney(dollars(diff)) + " in interest", Post: " here."}
	case diff < 0:
		ins = Insight{Pre: "Here snowball actually costs ", Strong: fmtMoney(-dollars(diff)) + " less", Post: " than avalanche."}
	default:
		ins = Insight{Pre: "Both strategies ", Strong: "cost the same", Post: " with these debts."}
	}
	ci.Summary, cf.Summary = ins.Text(), ins.Text()
	ci.Responsive, cf.Responsive = responsiveCharts, responsiveCharts
	return Figure{ID: "fig-strategy", Title: "Avalanche vs. snowball", Insight: ins, Charts: []Panel{
		{Label: "Total interest", Chart: chart.Bar(ci), Table: ci.Table()},
		{Label: "Months to your first win", Chart: chart.Bar(cf), Table: cf.Table()},
	}}
}
