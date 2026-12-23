package web

import (
	"github.com/nborkert/seaLevel/internal/chart"
	"github.com/nborkert/seaLevel/internal/finance"
)

func buildLoans(s *Server, in *Inputs) *Results {
	li := finance.DefaultLoanPlanInput()
	res := &Results{}
	// Federal balance from the snapshot: all student loans, balance-weighted APR.
	var bal, weighted float64
	for _, d := range in.Debts {
		if d.Type == "sl" {
			bal += d.Balance
			weighted += d.Balance * d.APR
		}
	}
	if bal > 0 {
		li.Balance = cents(bal)
		li.APR = roundCents(weighted / bal)
	} else {
		res.Notices = append(res.Notices, Notice{Tone: "info",
			Text: "There's no student loan in your snapshot, so we're showing a $30,000 example at 6.39%. Add one under Your snapshot to use your own."})
	}
	li.AGI = cents(in.AGI)
	li.Dependents = int(in.Dependents)
	li.IncomeGrowthPct = in.IncomeGrowth
	li.WaiveUnpaidInterest = in.WaiveInterest
	r := finance.CompareLoanPlans(li)
	engineNotices(res, r.Adjustments)
	std, rap := r.Standard, r.RAP
	res.Scene = loansScene(s, r)

	res.Tone = "info"
	res.Headline = Insight{Pre: "RAP would start at ", Strong: fmtMoneyCents(dollars(rap.FirstPayment)) + "/mo",
		Post: ", vs. " + fmtMoneyCents(dollars(std.FirstPayment)) + "/mo on the standard 10-year plan."}

	payoff := func(p finance.RepaymentPlan) (string, string) {
		if p.PaidOff {
			return fmtDuration(p.PayoffMonth), "paid off " + s.dateAt(p.PayoffMonth)
		}
		return "Not paid off", fmtMoney(dollars(p.Remaining)) + " left after " + fmtDuration(r.Rules.TermMonths)
	}
	sp, ss := payoff(std)
	rp, rs := payoff(rap)
	tier := "$10 minimum tier"
	if rap.TierPct > 0 {
		tier = fmtPct(float64(rap.TierPct)) + " of AGI tier"
	}
	res.Stats = []Stat{
		{Label: "Standard payment", Value: fmtMoneyCents(dollars(std.FirstPayment)) + "/mo", Sub: "fixed for 10 years"},
		{Label: "RAP payment (year 1)", Value: fmtMoneyCents(dollars(rap.FirstPayment)) + "/mo", Sub: tier},
		{Label: "Standard: time to pay off", Value: sp, Sub: ss},
		{Label: "RAP: time to pay off", Value: rp, Sub: rs},
		{Label: "Total paid, standard", Value: fmtMoney(dollars(std.TotalPaid))},
		{Label: "Total paid, RAP", Value: fmtMoney(dollars(rap.TotalPaid))},
	}
	res.Notices = append(res.Notices,
		Notice{Tone: "warn", Text: "Estimate, rules changed July 2026; confirm at StudentAid.gov. RAP rules last verified " + r.Rules.LastVerified + ".",
			Href: "https://studentaid.gov/articles/repayment-calculator/", LinkText: "Open the StudentAid.gov Repayment Calculator", Glossary: "rap", Term: "RAP"},
		Notice{Tone: "info", Text: waiverNote(in.WaiveInterest, rap)},
	)

	y, _ := startOfMonth(s.now())
	// 1. Payment over time.
	pay := chart.LineChart{ID: "loan-payments", Title: "Monthly payment over time", StartYear: y,
		Series: []chart.Series{
			{Name: "Standard 10-year", Points: paymentPoints(std), Color: 1, Dashed: true},
			{Name: "RAP (grows with income)", Points: paymentPoints(rap), Color: 3},
		}}
	ins1 := Insight{Pre: "RAP starts lower and ", Strong: "rises as your income grows", Post: "."}
	if rap.FirstPayment >= std.FirstPayment {
		ins1 = Insight{Pre: "At your income, RAP ", Strong: "starts at or above", Post: " the standard payment."}
	}
	// 2. Balance over time.
	balc := chart.LineChart{ID: "loan-balance", Title: "Loan balance over time", StartYear: y,
		Series: []chart.Series{
			{Name: "Standard 10-year", Points: monthly(std.Balance, false, 0), Color: 1, Dashed: true},
			{Name: "RAP", Points: monthly(rap.Balance, false, 0), Color: 3, Fill: true},
		}}
	var ins2 Insight
	switch {
	case !rap.PaidOff:
		ins2 = Insight{Pre: "At this income, RAP ", Strong: "doesn't pay the loan off within 30 years", Post: ": " + fmtMoney(dollars(rap.Remaining)) + " would be left."}
	case !std.PaidOff:
		ins2 = Insight{Pre: "RAP ", Strong: "pays the loan off in " + fmtDuration(rap.PayoffMonth), Post: "."}
	case rap.PayoffMonth > std.PayoffMonth:
		ins2 = Insight{Pre: "Lower payments mean a slower payoff: ", Strong: "RAP takes " + fmtDuration(rap.PayoffMonth-std.PayoffMonth) + " longer", Post: "."}
	case rap.PayoffMonth < std.PayoffMonth:
		ins2 = Insight{Pre: "As your income grows, RAP's payments rise and ", Strong: "pay the loan off " + fmtDuration(std.PayoffMonth-rap.PayoffMonth) + " sooner", Post: " than the standard plan."}
	default:
		ins2 = Insight{Pre: "Both plans ", Strong: "finish at the same time", Post: "."}
	}
	// 3. Total paid.
	tot := chart.BarChart{ID: "loan-total", Title: "Total paid over the life of the loan", Categories: []string{"Standard 10-year", "RAP"},
		Series:     []chart.BarSeries{{Name: "Total paid", Values: []float64{dollars(std.TotalPaid), dollars(rap.TotalPaid)}, Color: 1}},
		Horizontal: true, Compare: true, HideLegend: true}
	diff := rap.TotalPaid - std.TotalPaid
	ins3 := Insight{Pre: "RAP's lower payment now ", Strong: "costs " + fmtMoney(dollars(diff)) + " more in total", Post: "."}
	if diff <= 0 {
		ins3 = Insight{Pre: "Here RAP ", Strong: "costs " + fmtMoney(-dollars(diff)) + " less in total", Post: ", because its higher payments clear the loan sooner."}
		if !rap.PaidOff {
			ins3.Post = ", but only because the " + fmtMoney(dollars(rap.Remaining)) + " still owed after 30 years isn't counted here."
		}
	}
	pay.Summary, balc.Summary, tot.Summary = ins1.Text(), ins2.Text(), ins3.Text()
	pay.Responsive, balc.Responsive, tot.Responsive = responsiveCharts, responsiveCharts, responsiveCharts
	res.Figures = []Figure{
		fig("fig-loan-pay", "Monthly payment over time", ins1, chart.Line(pay), pay.Table()),
		fig("fig-loan-bal", "Balance over time", ins2, chart.Line(balc), balc.Table()),
		fig("fig-loan-total", "Total paid", ins3, chart.Bar(tot), tot.Table()),
	}
	res.Method = []MethodItem{
		{"Standard payment", "P × r ÷ (1 − (1 + r)^−120), with r = APR ÷ 12."},
		{"RAP tier", "AGI up to $10,000 pays $10/month. Each $10,000 above that adds 1 point, up to 10% above $100,000. The percentage applies to your whole AGI."},
		{"RAP payment", "max($10, AGI × tier % ÷ 12 − $50 × dependents), recalculated each year as income grows. Term up to 30 years."},
		{"What's left out", "The principal match and the unpaid-interest waiver (pending the final rule), consolidation, capitalization and PSLF."},
		{"Your balance", "The total of the student loans in your snapshot, at their balance-weighted APR."},
	}
	res.Sources = []Source{{What: "RAP rules", Value: "version " + r.Rules.Version, URL: r.Rules.SourceURL, Verified: r.Rules.LastVerified}}
	return res
}

func waiverNote(on bool, rap finance.RepaymentPlan) string {
	if on {
		return "Including the unpaid-interest waiver: " + fmtMoney(dollars(rap.InterestWaived)) + " of interest waived. The government's principal match (up to $50/month) is not modeled until the final rule is confirmed."
	}
	return "This estimate shows the RAP base payment only. The unpaid-interest waiver (turn it on above) and the government's principal match are left out until the final rule is confirmed, so real RAP balances may fall faster."
}

// paymentPoints plots a plan's monthly payment from today (month 0 shows
// the first payment) through its last full payment. The smaller final
// payment is left to the table, so the step line doesn't dip at the end.
func paymentPoints(p finance.RepaymentPlan) []chart.Point {
	pay := p.Payment
	if len(pay) < 2 {
		return nil
	}
	end := len(pay) - 1
	if p.PaidOff && p.PayoffMonth > 1 && p.PayoffMonth < len(pay) {
		end = p.PayoffMonth
		if pay[end] < pay[end-1] {
			end--
		}
	}
	series := append([]finance.Cents{pay[1]}, pay[1:end+1]...)
	return monthly(series, false, 0)
}
