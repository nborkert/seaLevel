package web

import (
	"strconv"
	"strings"

	"github.com/nborkert/seaLevel/internal/chart"
	"github.com/nborkert/seaLevel/internal/finance"
)

// M8 Planning for a baby (PRD §5.8). The engine (finance.PlanBaby) owns
// every number; this file arranges them into the headline, tiles, notices
// and four figures.

// babyDisclaimer is shown above M8's results (PRD §5.8, §6.5).
const babyDisclaimer = "Planning estimate only. This is not medical, tax, legal or financial advice. " +
	"Costs vary widely by location, insurance plan and family. Leave, FSA and tax-credit eligibility depend on your employer, " +
	"your state and IRS rules (2026 figures, last verified 2026-12-20). Check with HR, your state's paid-leave program and IRS.gov before deciding."

const (
	trumpAccountsURL = "https://www.irs.gov/faqs/trump-accounts-frequently-asked-questions"
	fmlaURL          = "https://www.dol.gov/agencies/whd/fact-sheets/28-FMLA"
	paidLeaveURL     = "https://www.newamerica.org/insights/explainer-paid-leave-benefits-and-funding-in-the-united-states/"
)

func babyInput(in *Inputs) finance.BabyInput {
	fs := finance.FilingSingle
	if in.Joint {
		fs = finance.FilingJoint
	}
	return finance.BabyInput{
		TakeHome: cents(in.TakeHome), Rent: cents(in.Rent), OtherEssentials: cents(in.Essentials),
		Debts: financeDebts(in), AGI: cents(in.AGI), Filing: fs,
		ArrivalMonths: int(in.BabyMonths), Childcare: cents(in.Childcare), OtherCosts: cents(in.BabyOther),
		Insurance: cents(in.BabyInsurance), OneTime: cents(in.BabyOneTime), LeaveWeeks: int(in.LeaveWeeks),
		LeavePayPct: in.LeavePay, SharePct: in.CostShare, Saved: cents(in.BabySaved), DependentCareFSA: in.DCFSA,
	}
}

// mc formats cents with cents ("$423.56"); mw formats whole dollars.
func mc(c finance.Cents) string { return fmtMoneyCents(dollars(c)) }
func mw(c finance.Cents) string { return fmtMoney(dollars(c)) }

func buildBaby(s *Server, in *Inputs) *Results {
	r := finance.PlanBaby(babyInput(in))
	bi, p := r.Input, r.Plan
	n := p.ArrivalMonths
	q := in.Query()
	res := &Results{Disclaimer: babyDisclaimer, Scene: babyScene(s, r)}
	engineNotices(res, r.Adjustments)

	// Headline: the first case that matches (PRD §5.8, rulings P-3, P-5).
	switch {
	case r.Overspent:
		res.Tone = "warn"
		post := " a month."
		if n >= 1 && p.SavePerMonth > 0 {
			post += " So there's no room yet to save the " + mc(p.SavePerMonth) + " a month this plan needs."
		}
		res.Headline = Insight{Pre: "Your essentials and minimums already exceed take-home pay by ", Strong: mc(-r.FreeCashToday),
			Post: post + " Start with the Snapshot."}
		res.Notices = append(res.Notices, Notice{Tone: "warn",
			Text: "Closing that monthly gap comes first. The numbers below still show what a baby would add.",
			Href: hrefQ("/", q), LinkText: "Open your snapshot"})
	case p.OngoingShortfall:
		res.Tone = "warn"
		res.Headline = Insight{Pre: "After leave, your budget would run ", Strong: mc(-p.FreeCashAfterLeave) + " short every month", Post: "."}
	case p.Target == 0:
		res.Tone = "good"
		res.Headline = Insight{Strong: "Your budget covers year one", Post: " without a baby fund."}
	case p.Covered: // Target > 0 and bfs ≥ Target
		res.Tone = "good"
		res.Headline = Insight{Strong: "You've already set aside enough", Post: " for year one."}
	case n == 0:
		res.Tone = "info"
		res.Headline = Insight{Pre: "You'd need ", Strong: mw(p.Need) + " set aside now", Post: " to get through year one."}
	default:
		res.Tone = "info"
		res.Headline = Insight{Pre: "Save ", Strong: mc(p.SavePerMonth) + " a month for " + plural(n, "month", "months"),
			Post: " to build a " + mw(p.Target) + " baby-ready fund."}
	}

	// Stat tiles.
	fundSub := "cash on hand when the baby arrives"
	if p.OngoingShortfall {
		fundSub = "covers year one only"
	}
	if bi.Saved > 0 {
		fundSub += "; " + mw(bi.Saved) + " already set aside"
	}
	saveStat := Stat{Label: "Save per month", Value: mc(p.SavePerMonth), Sub: "until " + s.dateAt(n)}
	if n == 0 {
		saveStat = Stat{Label: "Needed now", Value: mw(p.Need), Sub: "arriving this month: no time to save"}
	}
	if p.Covered {
		saveStat.Tone = "good"
	}
	fcaTone := ""
	if p.OngoingShortfall {
		fcaTone = "bad"
	}
	lostSub := plural(bi.LeaveWeeks, "week", "weeks") + " at " + fmtPct(bi.LeavePayPct) + " pay"
	res.Stats = []Stat{
		{Label: "Baby-ready fund", Value: mw(p.Target), Sub: fundSub},
		saveStat,
		{Label: "Free cash after leave", Value: mc(p.FreeCashAfterLeave), Sub: "a month, vs. " + mc(r.FreeCashToday) + " today", Tone: fcaTone},
		{Label: "Pay lost during leave", Value: mw(p.LostPayTotal), Sub: lostSub},
	}

	for _, nt := range babyNotices(in, r, q) {
		if nt.Tone == "info" {
			res.After = append(res.After, nt) // background facts go below the charts
		} else {
			res.Notices = append(res.Notices, nt)
		}
	}
	res.Figures = []Figure{
		babyMonthFigure(s, r),
		babyTimelineFigure(s, r),
		babyWaterfallFigure(s, r),
		babyTimingFigure(s, r),
	}
	res.Method = babyMethod(r)
	res.Sources = babySources()
	return res
}

func babyNotices(in *Inputs, r finance.BabyResult, q string) []Notice {
	bi, p, tax := r.Input, r.Plan, r.Tax
	var out []Notice
	// Ruling P-3: only with a saving period and non-negative free cash today
	// (otherwise the headline already carries the message).
	if p.ArrivalMonths >= 1 && r.FreeCashToday >= 0 && p.SavePerMonth > r.FreeCashToday {
		out = append(out, Notice{Tone: "warn", Text: "That's more than your free cash today (" + mc(r.FreeCashToday) +
			"). A later date, lower costs or paid leave would close the gap."})
	}
	if p.OngoingShortfall {
		m := finance.ComputeMatch(cents(in.Salary), in.Contrib, in.MatchRate, in.MatchCap)
		if m.Missed == 0 && m.Available > 0 {
			out = append(out, Notice{Tone: "warn",
				Text: "If you lower your 401(k) below the match cap to make room, you'd give up up to " + mw(m.Available) + " a year in employer match.",
				Href: hrefQ("/match", q), LinkText: "See your match"})
		}
	}
	out = append(out, Notice{Tone: "info",
		Text: "FMLA job protection usually requires 12 months and 1,250 hours with your employer, at a site with 50+ employees, and the leave is unpaid. Check with HR, especially if you're new in your job.",
		Href: fmlaURL, LinkText: "DOL FMLA fact sheet"})
	if bi.LeavePayPct == 0 {
		out = append(out, Notice{Tone: "info",
			Text: "In 2023 only 27% of workers had paid family leave through work. 13 states and DC have state programs that replace part of your pay. Check your state and your employer's policy.",
			Href: paidLeaveURL, LinkText: "State paid-leave programs"})
	}
	if bi.Childcare > 0 {
		lead := "If your employer offers a Dependent Care FSA (up to " + mw(r.Rules.DCFSALimit) + " in 2026), it could save"
		if bi.DependentCareFSA {
			lead = "Using your employer's Dependent Care FSA (up to " + mw(r.Rules.DCFSALimit) + " in 2026) could save"
		}
		out = append(out, Notice{Tone: "info", Text: lead + " about " + mw(tax.FSAAlt) + " a year, compared with a " +
			mw(tax.CDCCAlt) + " credit. You can't use both on the same dollars."})
	}
	for _, d := range in.Debts {
		if d.Type == "sl" {
			nt := Notice{Tone: "info", Text: "On the RAP plan, each dependent lowers your payment by $50/month.", Glossary: "rap", Term: "RAP"}
			if dep := int(in.Dependents); dep < finance.MaxDependents {
				nt.Href, nt.LinkText = "/student-loans?"+withParam(q, "dep", strconv.Itoa(dep+1)), "See your loan estimate with one more dependent"
			} else { // already at the M7 maximum: don't promise one more
				nt.Href, nt.LinkText = hrefQ("/student-loans", q), "See your loan estimate with your "+strconv.Itoa(dep)+" dependents"
			}
			out = append(out, nt)
			break
		}
	}
	if bi.AGI < 35_000_00 {
		out = append(out, Notice{Tone: "info", Text: "At lower incomes the Child Tax Credit may be limited to its refundable part (up to " +
			mw(r.Rules.ACTCMax) + "), and the care credit doesn't refund. These estimates may be high."})
	}
	out = append(out,
		Notice{Tone: "info", Text: "Children born 2025–2028 who are U.S. citizens with an SSN may get a one-time $1,000 federal deposit in a Trump Account (elect it on IRS Form 4547). It goes to the child's account, so it isn't counted here.",
			Href: trumpAccountsURL, LinkText: "IRS Trump Accounts FAQ"},
		Notice{Tone: "info", Text: "This fund is on top of your emergency fund.", Href: hrefQ("/emergency-fund", q), LinkText: "Build your emergency fund"},
	)
	return out
}

// withParam returns query q with key set to val (any earlier value removed).
func withParam(q, key, val string) string {
	var parts []string
	for _, kv := range strings.Split(q, "&") {
		if kv == "" || kv == key || strings.HasPrefix(kv, key+"=") {
			continue
		}
		parts = append(parts, kv)
	}
	return strings.Join(append(parts, key+"="+val), "&")
}

// 1. Your month: today vs. after leave.
func babyMonthFigure(s *Server, r finance.BabyResult) Figure {
	bi, p, tax := r.Input, r.Plan, r.Tax
	a := p.AfterLeave
	fca := p.FreeCashAfterLeave
	income := bi.TakeHome + tax.Monthly
	after := "After leave (" + s.dateAt(p.AfterLeaveMonth) + ")"
	if tax.Monthly > 0 {
		after += ": take-home + " + mw(tax.Monthly) + " tax help"
	}
	pos := func(c finance.Cents) float64 { return dollars(max(0, c)) }
	c := chart.BarChart{ID: "baby-month", Title: "Your month: today vs. after leave", Horizontal: true, Stacked: true, WrapLabels: true,
		Categories: []string{"Today", after},
		Series: []chart.BarSeries{
			{Name: "Rent + utilities", Values: []float64{dollars(bi.Rent), dollars(bi.Rent)}, Color: 1},
			{Name: "Other essentials", Values: []float64{dollars(bi.OtherEssentials), dollars(bi.OtherEssentials)}, Color: 4},
			{Name: "Debt payments", Values: []float64{dollars(r.DebtPayToday), dollars(a.DebtPay)}, Color: 2},
			{Name: "Childcare", Values: []float64{0, dollars(a.Childcare)}, Color: 5},
			{Name: "Other baby costs + insurance", Values: []float64{0, dollars(a.OtherCosts + a.Insurance)}, Color: 7},
			{Name: "Free cash", Values: []float64{pos(r.FreeCashToday), pos(fca)}, Color: 3},
		}}
	if r.FreeCashToday < 0 {
		c.Overlays = append(c.Overlays, chart.Overlay{Category: 0, From: dollars(bi.TakeHome), To: dollars(bi.TakeHome - r.FreeCashToday), Label: "Shortfall " + mw(-r.FreeCashToday)})
	}
	if fca < 0 {
		c.Overlays = append(c.Overlays, chart.Overlay{Category: 1, From: dollars(income), To: dollars(income - fca), Label: "Shortfall " + mw(-fca)})
	}
	var ins Insight
	switch {
	case r.FreeCashToday >= 0 && fca < 0:
		ins = Insight{Pre: "Free cash of " + mw(r.FreeCashToday) + " a month ", Strong: "turns into a " + mw(-fca) + " shortfall", Post: " after leave."}
	case fca < r.FreeCashToday:
		ins = Insight{Pre: "Free cash drops ", Strong: "from " + mw(r.FreeCashToday) + " to " + mw(fca), Post: " a month."}
	case fca == r.FreeCashToday:
		ins = Insight{Pre: "Free cash ", Strong: "stays at " + mw(fca), Post: " a month."}
	default: // it rises: name only the causes that are actually there
		freed := r.DebtPayToday - a.DebtPay
		why := " a month."
		switch {
		case freed > 0 && tax.Monthly > 0:
			why = " a month, as debts paid off by then free up " + mw(freed) + " and tax help adds " + mw(tax.Monthly) + "."
		case freed > 0:
			why = " a month, as debts paid off by then free up " + mw(freed) + "."
		case tax.Monthly > 0:
			why = " a month, thanks to " + mw(tax.Monthly) + " of tax help."
		}
		ins = Insight{Pre: "Free cash goes ", Strong: "from " + mw(r.FreeCashToday) + " to " + mw(fca), Post: why}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	t := chart.Table{Caption: c.Title, Header: []string{"", "Rent + utilities", "Other essentials", "Debt payments", "Childcare",
		"Other baby costs + insurance", "Free cash (− = shortfall)", "Money in"}}
	t.Rows = [][]string{
		{"Today", mc(bi.Rent), mc(bi.OtherEssentials), mc(r.DebtPayToday), mc(0), mc(0), mc(r.FreeCashToday), mc(bi.TakeHome) + " take-home"},
		{after, mc(bi.Rent), mc(bi.OtherEssentials), mc(a.DebtPay), mc(a.Childcare), mc(a.OtherCosts + a.Insurance), mc(fca),
			mc(income) + " (" + mc(bi.TakeHome) + " + " + mc(tax.Monthly) + " tax help)"},
	}
	f := fig("fig-baby-month", "Your month: today vs. after leave", ins, chart.Bar(c), t)
	f.Note = "After leave (" + s.dateAt(p.AfterLeaveMonth) + ", your first full month back at work), money in is take-home " + mw(bi.TakeHome) +
		" + " + mc(tax.Monthly) + " tax help = " + mc(income) + " a month."
	if fca < 0 {
		f.Note += " The hatched part is spending beyond that: the shortfall."
	}
	return f
}

// 2. Year-one cash timeline.
func babyTimelineFigure(s *Server, r finance.BabyResult) Figure {
	p, tl := r.Plan, r.Timeline
	n := p.ArrivalMonths
	y, _ := startOfMonth(s.now())
	nameA := "Saving " + mc(p.SavePerMonth) + "/month"
	if n == 0 {
		nameA = "No time to save"
	}
	nameB := "With no baby fund"
	pts := func(vals []finance.Cents, before finance.Cents) []chart.Point {
		var out []chart.Point
		if n > 0 {
			out = append(out, chart.Point{X: 0, Y: dollars(vals[0])}, chart.Point{X: float64(n), Y: dollars(before)})
		}
		for m := n; m < len(vals); m++ {
			out = append(out, chart.Point{X: float64(m), Y: dollars(vals[m])})
		}
		return out
	}
	c := chart.LineChart{ID: "baby-timeline", Title: "Year-one cash timeline", StartYear: y,
		Series: []chart.Series{
			{Name: nameA, Points: pts(tl.WithFund, tl.WithFundBeforeOneTime), Color: 3, Fill: true},
			{Name: nameB, Points: pts(tl.NoFund, tl.NoFundBeforeOneTime), Color: 8, Dashed: true},
		}}
	c.Markers = append(c.Markers, chart.Marker{X: float64(n), Label: "Baby arrives"})
	if lc := p.LeaveMonthsCeil; lc > 0 {
		c.Markers = append(c.Markers, chart.Marker{X: float64(n + min(lc, finance.BabyYearMonths)), Label: "Leave ends"})
	}
	if tl.LowNoFund < 0 {
		c.Markers = append(c.Markers, chart.Marker{X: float64(tl.LowNoFundMonth), Y: dollars(tl.LowNoFund), Dot: true,
			Label: mw(tl.LowNoFund) + " (" + s.dateAt(tl.LowNoFundMonth) + ")"})
	}
	var ins Insight
	switch {
	case p.Target == 0:
		ins = Insight{Pre: "Your budget ", Strong: "covers year one without a baby fund", Post: "."}
	case tl.LowNoFund < 0:
		ins = Insight{Pre: "Without a fund you'd be ", Strong: mw(-tl.LowNoFund) + " short by " + s.dateAt(tl.LowNoFundMonth), Post: ", most likely on a credit card."}
		if n > 0 {
			ins.Post += " Saving " + mc(p.SavePerMonth) + " a month carries you through leave instead."
		}
	default:
		ins = Insight{Pre: "What you've set aside ", Strong: "carries you through year one", Post: "."}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts

	t := chart.Table{Caption: c.Title, Header: []string{"When", nameA, nameB, "Pay lost", "Childcare", "Other baby costs + insurance",
		"Child Tax Credit", "Care tax help", "Net this month"}}
	blank := []string{"—", "—", "—", "—", "—", "—"}
	t.Rows = append(t.Rows, append([]string{"Today", mc(tl.WithFund[0]), mc(tl.NoFund[0])}, blank...))
	if n > 0 {
		if n > 1 {
			t.Rows = append(t.Rows, append([]string{"Months 1–" + strconv.Itoa(n) + " (saving)", "+" + mc(p.SavePerMonth) + " a month", "+$0.00"}, blank...))
		}
		t.Rows = append(t.Rows, append([]string{s.dateAt(n) + ": before one-time costs", mc(tl.WithFundBeforeOneTime), mc(tl.NoFundBeforeOneTime)}, blank...))
	}
	t.Rows = append(t.Rows, append([]string{s.dateAt(n) + ": one-time costs paid (−" + mc(p.OneTimeShare) + ")", mc(tl.WithFund[n]), mc(tl.NoFund[n])}, blank...))
	for _, m := range p.Months[:finance.BabyYearMonths] {
		t.Rows = append(t.Rows, []string{
			s.dateAt(m.Month) + " (month " + strconv.Itoa(m.K) + ")", mc(tl.WithFund[m.Month]), mc(tl.NoFund[m.Month]),
			mc(m.LostPay), mc(m.Childcare), mc(m.OtherCosts + m.Insurance), mc(r.Tax.CTCMonthly), mc(r.Tax.CareMonthly), mc(m.Net),
		})
	}
	return fig("fig-baby-timeline", "Year-one cash timeline", ins, chart.Line(c), t)
}

// 3. What the baby-ready fund covers.
func babyWaterfallFigure(s *Server, r finance.BabyResult) Figure {
	p := r.Plan
	if p.Target == 0 {
		return Figure{ID: "fig-baby-fund", Title: "What the baby-ready fund covers",
			Insight: Insight{Pre: "", Strong: "No fund needed", Post: ": your budget covers year one."}}
	}
	through := "through " + s.dateAt(p.LowMonth)
	// Ruling P-4: the free-cash step reads as a shortfall when Σ FCF < 0.
	freeLabel, freeVal := "Your usual free cash", -p.FreeCashToLow
	if p.FreeCashToLow < 0 {
		freeLabel = "Your budget shortfall"
	}
	steps := []chart.Step{{Label: "One-time costs", Value: dollars(p.OneTimeShare)}}
	if p.LowK > 0 { // k* = 0: only the one-time step and the total
		steps = append(steps,
			chart.Step{Label: "Pay lost during leave", Value: dollars(p.LostToLow)},
			chart.Step{Label: "Baby costs", Value: dollars(p.BabyToLow)},
			chart.Step{Label: freeLabel, Value: dollars(freeVal)},
			chart.Step{Label: "Tax help", Value: -dollars(p.TaxHelpToLow)},
		)
	}
	steps = append(steps, chart.Step{Label: "Baby-ready fund", Total: true})
	c := chart.WaterfallChart{ID: "baby-fund", Title: "What the baby-ready fund covers, " + through, Steps: steps, LabelLane: true}
	type piece struct {
		v    finance.Cents
		text string
	}
	lost := "Pay lost during leave is"
	if r.Input.LeavePayPct == 0 {
		lost = "Unpaid leave is"
	}
	pieces := []piece{{p.LostToLow, lost}, {p.OneTimeShare, "One-time costs are"}, {p.BabyToLow, "Baby costs are"}}
	if p.FreeCashToLow < 0 {
		pieces = append(pieces, piece{-p.FreeCashToLow, "Your budget shortfall is"})
	}
	big := pieces[0]
	for _, pc := range pieces[1:] {
		if pc.v > big.v {
			big = pc
		}
	}
	ins := Insight{Strong: big.text + " the biggest piece: " + mw(big.v) + ".", Post: " These add up, month by month, to the low point in " + s.dateAt(p.LowMonth) + "."}
	if p.LowK == 0 {
		ins.Post = " Your monthly budget covers everything after the arrival, so the fund only needs to cover the one-time costs."
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	f := fig("fig-baby-fund", "What the baby-ready fund covers", ins, chart.Waterfall(c), c.Table())
	f.Note = "Costs and tax help are your share (" + fmtPct(r.Input.SharePct) + "). Each line sums the months from the arrival " + through + ", the low point."
	return f
}

func timingLabel(n int, you bool) string {
	var l string
	switch {
	case n == 0:
		l = "Now"
	case n%12 == 0:
		l = "In " + fmtYears(n/12)
	default:
		l = "In " + fmtDuration(n)
	}
	if you {
		l += " (you)"
	}
	return l
}

// 4. When should the baby arrive?
func babyTimingFigure(s *Server, r finance.BabyResult) Figure {
	var cats []string
	var save, fca []float64
	t := chart.Table{Caption: "When should the baby arrive?", Header: []string{"Arrives", "Baby-ready fund", "Save per month", "Free cash after leave"}}
	var missing []bool
	for i, p := range r.Timing {
		l := timingLabel(p.ArrivalMonths, i == r.UserTiming)
		sv := mc(p.SavePerMonth)
		// AC8.23: arriving now has no saving bar; the label carries the need.
		now := p.ArrivalMonths == 0
		if now {
			sv = "— (" + mw(p.Need) + " needed now)"
			l += ": " + mw(p.Need) + " needed now"
		}
		cats = append(cats, l)
		save = append(save, dollars(p.SavePerMonth))
		missing = append(missing, now)
		fca = append(fca, dollars(p.FreeCashAfterLeave))
		t.Rows = append(t.Rows, []string{l + ", " + s.dateAt(p.ArrivalMonths), mc(p.Target), sv, mc(p.FreeCashAfterLeave)})
	}
	c := chart.BarChart{ID: "baby-timing", Title: "When should the baby arrive?", Horizontal: true, WrapLabels: true, Categories: cats,
		Series: []chart.BarSeries{
			{Name: "Save per month", Values: save, Color: 1, Missing: missing},
			{Name: "Free cash after leave", Values: fca, Color: 3},
		},
		RefLines: []chart.RefLine{{Value: dollars(r.FreeCashToday), Label: "Free cash today " + mw(r.FreeCashToday)}}}

	// Ruling P-2: always compare the 12- and 36-month rows.
	ins := Insight{Pre: "Time helps twice: ", Strong: "more months to save, and fewer debts", Post: "."}
	note := r.TimingNote
	if note.From >= 0 && note.To >= 0 {
		a, b := r.Timing[note.From], r.Timing[note.To]
		ins = Insight{Pre: "Waiting from 1 to 3 years ", Strong: "cuts the monthly saving from " + mc(a.SavePerMonth) + " to " + mc(b.SavePerMonth), Post: "."}
		if note.Covered {
			ins = Insight{Strong: "Time to save matters less here", Post: ": your plan is already covered."}
		}
		if note.ShowFreed() {
			if len(note.FreedDebts) == 1 {
				ins.Post += " Paying off your " + strings.ToLower(r.Input.Debts[note.FreedDebts[0]].Label) + " first adds " + mw(note.FreedMonthly) + "/month of room."
			} else {
				ins.Post += " Debts paid off by then add " + mw(note.FreedMonthly) + "/month of room."
			}
		}
	}
	c.Summary, c.Responsive = ins.Text(), responsiveCharts
	return fig("fig-baby-timing", "When should the baby arrive?", ins, chart.Bar(c), t)
}

func babyMethod(r finance.BabyResult) []MethodItem {
	rules := r.Rules
	return []MethodItem{
		{"Scope", "One child, first year, 2026 federal rules. The months before the arrival are your saving period; the one-time costs are paid in the arrival month, then we follow the next 12 months."},
		{"Leave", "Weeks of leave × 12 ÷ 52 gives months of leave (12 weeks is about 2.77 months). A month you're partly on leave counts partly. Lost pay = take-home × (1 − leave pay %) for the part of the month you're on leave. Leave pay is applied to take-home pay as an approximation; state programs pay a percentage of gross wages."},
		{"Your free cash", "Take-home − rent − other essentials − the debt payments due that month at your minimums (the Debt payoff baseline, with no extra). Debts paid off before the baby arrives free up cash."},
		{"Baby costs", "Your share of childcare (none while you're on leave), other baby costs and added insurance."},
		{"Tax help", "Child Tax Credit " + mw(rules.CTC) + " (less $50 per $1,000 of AGI over $200,000, or $400,000 if filing jointly), plus the child and dependent care credit (20% to 50% of up to " + mw(rules.CDCCExpenseLimit1) + " of childcare, depending on AGI) or Dependent Care FSA savings (up to " + mw(rules.DCFSALimit) + " × 22% income tax + 7.65% FICA, an estimate). FSA dollars can't also count toward the credit. Your share is spread evenly over the year; in reality credits arrive at tax time unless you adjust withholding (Form W-4). The care credit is nonrefundable, so we assume you owe enough federal tax to use it."},
		{"Baby-ready fund", "Starting with your share of the one-time costs, we add each month's net cash (free cash − lost pay − baby costs + tax help). The fund is the lowest point that running total reaches in year one: the cash you'd need on hand at the arrival so you never dip below $0."},
		{"Save per month", "What's still needed after what you've set aside, divided by the months until the arrival, rounded up to the cent."},
		{"Free cash after leave", "Net cash in the first full month back at work. If it's below $0, the shortfall continues every month and the fund covers year one only."},
		{"Timing comparison", "The same math with the baby arriving in 1, 2, 3 and 5 years (and your own date)."},
		{"Held at today's prices", "No raises or inflation, and the fund earns no interest. Childcare prices have been rising faster than inflation."},
		{"Left out", "State taxes and credits, state paid-leave formulas, second children, years 2 to 17, and the Trump Account deposit (it goes to the child's account)."},
	}
}

// babySources lists M8's constants and defaults (PRD §5.8, §6.5); they are
// also on the About page.
func babySources() []Source {
	rules := finance.Baby2026
	v := rules.LastVerified
	return []Source{
		{What: "Child Tax Credit (2026)", Value: mw(rules.CTC) + " per child, up to " + mw(rules.ACTCMax) + " refundable; less $50 per $1,000 of AGI over $200,000 (single) or $400,000 (joint)", URL: rules.CTCSourceURL, Verified: v},
		{What: "Child and dependent care credit (2026)", Value: "50% at AGI up to $15,000, falling to 35%, then to 20% above $103,000 (single) or $206,000 (joint), on up to " + mw(rules.CDCCExpenseLimit1) + " for one child", URL: rules.CDCCSourceURL, Verified: v},
		{What: "Dependent Care FSA limit (2026)", Value: mw(rules.DCFSALimit) + " per household; savings valued at 22% income tax + 7.65% FICA (estimate)", URL: rules.DCFSASourceURL, Verified: v},
		{What: "Default childcare", Value: "$1,250 a month (full-time infant center care, about $15,000 a year)", URL: "https://info.childcareaware.org/price-and-supply-2025", Verified: v},
		{What: "Default other baby costs", Value: "$500 a month (diapers, formula, clothing, supplies; secondary reporting of BabyCenter 2025)", URL: "https://www.consumeraffairs.com/news/a-baby-now-costs-more-than-20000-in-the-first-year-research-says-021925.html", Verified: v},
		{What: "Default added health insurance", Value: "$243 a month (employee-plus-one minus single coverage, MEPS-IC 2024)", URL: "https://meps.ahrq.gov/mepsweb/data_files/publications/rf54/rf54.shtml", Verified: v},
		{What: "Default one-time costs", Value: "$4,550: birth and newborn care out of pocket $3,200 (Peterson-KFF) plus nursery and gear $1,350 (BabyCenter)", URL: "https://www.kff.org/health-costs/health-costs-associated-with-pregnancy-childbirth-and-postpartum-care/", Verified: v},
		{What: "Default leave", Value: "12 weeks unpaid (the FMLA length)", URL: fmlaURL, Verified: v},
		{What: "Trump Accounts", Value: "$1,000 one-time federal deposit for eligible children born 2025–2028 (not counted)", URL: trumpAccountsURL, Verified: v},
	}
}
