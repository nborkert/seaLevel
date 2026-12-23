package web

import (
	"math"
	"strconv"
	"strings"

	"github.com/nborkert/seaLevel/internal/chart"
	"github.com/nborkert/seaLevel/internal/finance"
)

// ladderModule maps the engine's module names to web module IDs.
var ladderModule = map[string]string{
	"snapshot": "debts", "payoff": "debts", "match": "match",
	"emergency": "emergency", "payvsinvest": "invest",
}

var ladderLinkText = map[int]string{
	1: "Plan your debt payments",
	2: "Build your emergency fund",
	3: "Check your match",
	4: "Make a payoff plan",
	5: "Set your cushion target",
	6: "Compare paying vs. investing",
}

func buildSnapshot(s *Server, in *Inputs) *Results {
	r := finance.Snapshot(snapshotInput(in))
	res := &Results{Scene: snapshotScene(r)}
	engineNotices(res, r.Adjustments)
	q := in.Query()

	fcf := r.FreeCashFlow
	if r.Overspent {
		res.Tone = "warn"
		res.Headline = Insight{
			Pre:    "Your essentials and minimums exceed take-home pay by ",
			Strong: fmtMoneyCents(-dollars(fcf)) + " a month",
			Post:   ". That's more common than you'd think, and it's fixable. Small changes on either side add up.",
		}
	} else {
		res.Tone = "good"
		res.Headline = Insight{
			Pre:    "After essentials and minimums, you have ",
			Strong: fmtMoneyCents(dollars(fcf)) + " a month",
			Post:   " to point at your goals.",
		}
	}

	rentPct := r.RentShare * 100
	rentStat := Stat{Label: "Rent share of take-home", Value: fmtPct1(rentPct), Sub: "Guideline: 30% or less"}
	if r.RentShareUndefined {
		rentStat.Value, rentStat.Sub = "n/a", "enter your take-home pay"
	} else if r.RentOverReference {
		rentStat.Tone = "warn"
	}
	cushion := Stat{Label: "Emergency cushion", Value: strconv.FormatFloat(math.Round(r.EmergencyMonths*100)/100, 'f', 2, 64) + " mo",
		Sub: "of essentials (" + fmtMoney(dollars(r.Essentials)) + "/mo)"}
	if r.EmergencyMonths < 1 {
		cushion.Tone = "warn"
	}
	match := Stat{Label: "Match missed", Value: fmtMoney(dollars(r.MatchMissed)) + "/yr", Sub: fmtMoney(dollars(r.MatchMissedMonthly)) + " a month"}
	if r.MatchMissed > 0 {
		match.Tone = "bad"
	} else {
		match.Tone, match.Sub = "good", "You get the full match"
	}
	debtFree := "Not at these minimums"
	if len(in.Debts) == 0 {
		debtFree = "Already!"
	} else if r.DebtFree {
		debtFree = s.dateAt(r.DebtFreeMonth)
	}
	res.Stats = []Stat{
		{Label: "Free cash flow", Value: fmtMoneyCents(dollars(fcf)), Sub: "per month", Tone: map[bool]string{true: "bad", false: "good"}[r.Overspent]},
		rentStat,
		cushion,
		match,
		{Label: "Total debt", Value: fmtMoney(dollars(r.TotalDebt)), Sub: "avg APR " + fmtPct(math.Round(r.WeightedAPR*100)/100)},
		{Label: "Debt-free (minimums only)", Value: debtFree},
	}

	if r.Overspent {
		res.Notices = append(res.Notices, Notice{Tone: "warn",
			Text: "Your essentials and minimums exceed take-home pay. The calculators that use extra cash start at $0 extra until this changes."})
	}
	for _, d := range r.Debts {
		if d.NeverPaysOff {
			res.Notices = append(res.Notices, Notice{Tone: "bad",
				Text: d.Debt.Label + ": this payment never pays the debt off. The minimum needs to beat the monthly interest of " + fmtMoneyCents(dollars(d.FirstMonthInterest)) + "."})
		}
	}

	// Ladder.
	for _, st := range r.Ladder {
		ls := LadderStep{Num: st.Number, Title: st.Title, Done: st.Status == finance.StepDone, Current: st.Number == r.NextStep}
		ls.Detail = ladderDetail(st, r)
		if mid := ladderModule[st.Module]; mid != "" && !ls.Done {
			if m := moduleByID(mid); m != nil {
				ls.Href, ls.Link = hrefQ(m.Path, q), ladderLinkText[st.Number]
			}
		}
		res.Ladder = append(res.Ladder, ls)
	}

	res.Figures = append(res.Figures, paycheckFigure(in, r), rentFigure(r))
	if len(r.DebtsByAPR) > 0 {
		res.Figures = append(res.Figures, debtSnapshotFigure(r))
	}

	res.Method = []MethodItem{
		{"Free cash flow", "Take-home pay − rent − other essentials − every debt minimum. Your 401(k) is pre-tax, so we assume it's already out of your take-home."},
		{"Rent share", "Rent + utilities ÷ take-home pay, compared with the common 30% guideline."},
		{"Emergency cushion", "Cash savings ÷ monthly essentials (rent + other essentials)."},
		{"Employer match", "Captured = salary × min(your %, cap %) × match rate. Missed = salary × cap % × match rate − captured."},
		{"Debt-free date", "Each debt paid at its own minimum, month by month: interest = balance × APR ÷ 12 (rounded to the cent), then the payment. No extra and no rollover."},
		{"Next-dollar ladder", "A common, general order of priorities. The high-interest line is a commonly cited 8% APR. It's education, not personal advice."},
	}
	return res
}

func ladderDetail(st finance.LadderStep, r finance.SnapshotResult) string {
	done := st.Status == finance.StepDone
	switch st.Number {
	case 1:
		if done {
			return "Your take-home covers essentials and every minimum."
		}
		return "Essentials and minimums are " + fmtMoneyCents(-dollars(r.FreeCashFlow)) + " a month more than take-home."
	case 2:
		starter := r.Essentials
		if starter < finance.StarterEmergencyFund {
			starter = finance.StarterEmergencyFund
		}
		if done {
			return "You have at least " + fmtMoney(dollars(starter)) + " set aside."
		}
		return "You have " + fmtMoney(dollars(r.Input.Cash)) + " of " + fmtMoney(dollars(starter)) + " (the greater of $1,000 or one month of essentials)."
	case 3:
		if done {
			return "You're getting all " + fmtMoney(dollars(r.MatchCaptured)) + " a year."
		}
		return "You're missing " + fmtMoney(dollars(r.MatchMissed)) + " a year. Contribute " + fmtPct(r.Input.MatchCapPct) + " to get it all."
	case 4:
		var high []string
		for _, d := range r.DebtsByAPR {
			if d.HighInterest && d.Debt.Balance > 0 {
				high = append(high, d.Debt.Label+" ("+fmtPct(d.Debt.APR)+")")
			}
		}
		if len(high) == 0 {
			return "No debt at 8% APR or more."
		}
		return "Expensive debt: " + strings.Join(high, ", ") + "."
	case 5:
		target := r.Essentials * finance.Cents(r.Input.EmergencyTargetMonths)
		if done {
			return "Your cushion covers " + plural(r.Input.EmergencyTargetMonths, "month", "months") + " of essentials."
		}
		return fmtMoney(dollars(r.Input.Cash)) + " of " + fmtMoney(dollars(target)) + " (" + plural(r.Input.EmergencyTargetMonths, "month", "months") + " of essentials)."
	case 6:
		return "Once the rungs above are done, compare investing more with prepaying lower-rate debt."
	}
	return ""
}

func paycheckFigure(in *Inputs, r finance.SnapshotResult) Figure {
	steps := []chart.Step{{Label: "Take-home pay", Value: dollars(r.Input.TakeHome)}}
	for _, sl := range r.Paycheck {
		if sl.Kind == "free" {
			continue
		}
		if sl.Amount == 0 && sl.Kind == "debt" {
			continue
		}
		label := sl.Label
		if sl.Kind == "debt" {
			label = strings.TrimSuffix(label, " minimum") + " (min.)"
		}
		steps = append(steps, chart.Step{Label: label, Value: -dollars(sl.Amount)})
	}
	steps = append(steps, chart.Step{Label: "Free cash", Total: true})
	c := chart.WaterfallChart{ID: "paycheck", Title: "Where your paycheck goes", Steps: steps, Format: chart.Currency}
	var ins Insight
	freePct := pctOf(maxC(r.FreeCashFlow, 0), r.Input.TakeHome)
	switch {
	case r.Overspent:
		ins = Insight{Pre: "Your bills add up to more than your paycheck: you're short ", Strong: fmtMoney(-dollars(r.FreeCashFlow)) + " a month", Post: "."}
	case r.RentShareUndefined:
		ins = Insight{Pre: "Enter your take-home pay to ", Strong: "see where your paycheck goes", Post: "."}
	case r.RentOverReference:
		ins = Insight{Pre: "About ", Strong: fmtPct1(freePct) + " of your paycheck is truly free", Post: ", and rent takes " + fmtPct1(r.RentShare*100) + ", above the 30% guideline."}
	default:
		ins = Insight{Pre: "About ", Strong: fmtPct1(freePct) + " of your paycheck is truly free", Post: ", and rent is within the 30% guideline."}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-paycheck", "Where your paycheck goes", ins, chart.Waterfall(c), c.Table())
}

func maxC(a, b finance.Cents) finance.Cents {
	if a > b {
		return a
	}
	return b
}

func rentFigure(r finance.SnapshotResult) Figure {
	share := r.RentShare * 100
	guide := dollars(r.Input.TakeHome) * finance.RentShareReferencePct / 100
	rent := dollars(r.Input.Rent)
	c := chart.BarChart{ID: "rent", Title: "Your rent vs. the 30% guideline",
		Categories: []string{"30% of take-home (guideline)", "Your rent + utilities (" + fmtPct1(share) + ")"},
		Series:     []chart.BarSeries{{Name: "Per month", Values: []float64{guide, rent}, Color: 4}},
		Horizontal: true, Compare: true, HideLegend: true}
	ins := Insight{Pre: "Rent takes ", Strong: fmtPct1(share), Post: " of your take-home pay."}
	if r.RentShareUndefined {
		// No guideline without take-home pay: show the rent alone.
		c.Categories = []string{"Your rent + utilities"}
		c.Series[0].Values = []float64{rent}
		c.Compare = false
		ins = Insight{Pre: "Rent share: ", Strong: "n/a, enter your take-home pay", Post: " to compare rent with the 30% guideline."}
	} else if r.RentOverReference {
		ins.Post = " of your take-home, " + fmtMoney(rent-guide) + " a month above the 30% line. Half of U.S. renters are in the same spot."
	} else if r.Input.TakeHome > 0 {
		ins.Post = " of your take-home, " + fmtMoney(guide-rent) + " a month under the 30% line."
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-rent", "Rent check", ins, chart.Bar(c), c.Table())
}

func debtSnapshotFigure(r finance.SnapshotResult) Figure {
	var cats []string
	hi := chart.BarSeries{Name: "8%+ APR (expensive)", Color: 2}
	lo := chart.BarSeries{Name: "Under 8% APR", Color: 1}
	var top finance.DebtRow
	for i, d := range r.DebtsByAPR {
		if i == 0 {
			top = d
		}
		tag := ""
		if d.HighInterest {
			tag = ", high interest"
		}
		cats = append(cats, d.Debt.Label+" · "+fmtPct(d.Debt.APR)+" APR"+tag)
		if d.HighInterest {
			hi.Values = append(hi.Values, dollars(d.Debt.Balance))
			lo.Values = append(lo.Values, 0)
		} else {
			hi.Values = append(hi.Values, 0)
			lo.Values = append(lo.Values, dollars(d.Debt.Balance))
		}
	}
	c := chart.BarChart{ID: "debts", Title: "Your debts, most expensive first", Categories: cats,
		Series: []chart.BarSeries{hi, lo}, Stacked: true, Horizontal: true, Format: chart.Currency}
	ins := Insight{Pre: "Your most expensive debt is ", Strong: top.Debt.Label + " at " + fmtPct(top.Debt.APR), Post: ", even if it isn't your biggest."}
	// Largest by balance.
	big := top
	for _, d := range r.DebtsByAPR {
		if d.Debt.Balance > big.Debt.Balance {
			big = d
		}
	}
	if big.Index == top.Index {
		ins.Post = ", and it's also your biggest."
	} else {
		ins.Post = ". " + big.Debt.Label + " is bigger (" + fmtMoney(dollars(big.Debt.Balance)) + ") but cheaper."
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-debts", "Debt snapshot", ins, chart.Bar(c), c.Table())
}
