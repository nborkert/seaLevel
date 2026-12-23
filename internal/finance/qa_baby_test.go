package finance_test

// QA (black-box) for M8 Planning for a Baby, PRD §5.8.
//
// Every expected number here was derived independently of the engine: the
// AC values by hand from the PRD formulas F1–F11, and the scenario table
// (qaBabyOracle) by a separate exact-decimal reference model written by QA
// (Python, Decimal, half-up) that re-implements the M2 baseline and F1–F11
// from the PRD text alone. See docs/TEST_REPORT_MATH.md §M8.

import (
	"testing"

	fin "github.com/nborkert/seaLevel/internal/finance"
)

func qaBabyDefaults() fin.BabyInput { return fin.DefaultBabyInput() }

func qaBaby(mod func(*fin.BabyInput)) fin.BabyResult {
	in := qaBabyDefaults()
	if mod != nil {
		mod(&in)
	}
	return fin.PlanBaby(in)
}

// The AC preamble defaults, restated from the PRD rather than trusted.
func TestQA_M8_DefaultsMatchPRD(t *testing.T) {
	in := qaBabyDefaults()
	wantEq(t, "th", in.TakeHome, C(3_900_00))
	wantEq(t, "rent", in.Rent, C(1_400_00))
	wantEq(t, "ess", in.OtherEssentials, C(900_00))
	wantEq(t, "agi", in.AGI, C(60_000_00))
	wantEq(t, "bby", in.ArrivalMonths, 24)
	wantEq(t, "chc", in.Childcare, C(1_250_00))
	wantEq(t, "bco", in.OtherCosts, C(500_00))
	wantEq(t, "bhp", in.Insurance, C(243_00))
	wantEq(t, "bot", in.OneTime, C(4_550_00))
	wantEq(t, "lvw", in.LeaveWeeks, 12)
	wantEq(t, "lvp", in.LeavePayPct, 0.0)
	wantEq(t, "shr", in.SharePct, 50.0)
	wantEq(t, "bfs", in.Saved, C(0))
	wantEq(t, "dcf", in.DependentCareFSA, false)
	wantEq(t, "fs", in.Filing, fin.FilingSingle)
	wantEq(t, "debts", len(in.Debts), 3)
	if adj := in.Clamp(); len(adj) != 0 {
		t.Errorf("defaults produce adjustments: %v", adj)
	}
}

// AC8.1: rate 35, CDCC 1,050 (= 35% × min(15,000, 3,000)), CTC 2,200,
// ctc_m = round(2,200 × .5 / 12) = 91.67, care_m = round(1,050 × .5 / 12) = 43.75.
func TestQA_AC8_1_TaxHelp(t *testing.T) {
	r := qaBaby(nil)
	wantEq(t, "rate", r.Tax.RatePct, 35)
	wantEq(t, "CDCC", r.Tax.CDCC, C(1_050_00))
	wantEq(t, "CTC", r.Tax.CTC, C(2_200_00))
	wantEq(t, "ctc_m", r.Tax.CTCMonthly, C(91_67))
	wantEq(t, "care_m", r.Tax.CareMonthly, C(43_75))
	wantEq(t, "tax help", r.Tax.Monthly, C(135_42))
	wantEq(t, "FSA", r.Tax.FSA, C(0))
	wantEq(t, "fsaSave", r.Tax.FSASave, C(0))
}

// AC8.2 plus the boundaries either side of every breakpoint.
func TestQA_AC8_2_CreditRateSchedule(t *testing.T) {
	R := fin.Baby2026
	cases := []struct {
		agi  C
		fs   fin.FilingStatus
		want int
	}{
		// PRD AC8.2
		{15_000_00, fin.FilingSingle, 50}, {16_000_00, fin.FilingSingle, 49}, {43_000_00, fin.FilingSingle, 36},
		{43_000_01, fin.FilingSingle, 35}, {75_000_00, fin.FilingSingle, 35}, {80_000_00, fin.FilingSingle, 32},
		{103_000_00, fin.FilingSingle, 21}, {103_000_01, fin.FilingSingle, 20},
		{80_000_00, fin.FilingJoint, 35}, {160_000_00, fin.FilingJoint, 32}, {206_001_00, fin.FilingJoint, 20},
		// QA boundaries (hand: 50 − ceil((agi−15k)/2k), then 35 − ceil((agi−U)/step))
		{0, fin.FilingSingle, 50}, {15_000_01, fin.FilingSingle, 49}, {17_000_00, fin.FilingSingle, 49},
		{17_000_01, fin.FilingSingle, 48}, {75_000_01, fin.FilingSingle, 34}, {77_000_00, fin.FilingSingle, 34},
		{77_000_01, fin.FilingSingle, 33}, {1_000_000_00, fin.FilingSingle, 20},
		{150_000_00, fin.FilingJoint, 35}, {150_000_01, fin.FilingJoint, 34}, {154_000_00, fin.FilingJoint, 34},
		{154_000_01, fin.FilingJoint, 33}, {206_000_00, fin.FilingJoint, 21}, {43_000_00, fin.FilingJoint, 36},
	}
	for _, c := range cases {
		if got := R.CareCreditRate(c.agi, c.fs); got != c.want {
			t.Errorf("rate(%v, %s) = %d, want %d", c.agi, c.fs, got, c.want)
		}
	}
}

// AC8.3 plus "$50 per $1,000 (or fraction)".
func TestQA_AC8_3_ChildTaxCreditPhaseOut(t *testing.T) {
	R := fin.Baby2026
	cases := []struct {
		agi  C
		fs   fin.FilingStatus
		want C
	}{
		{210_000_00, fin.FilingSingle, 1_700_00}, // PRD
		{210_000_00, fin.FilingJoint, 2_200_00},  // PRD
		{200_000_00, fin.FilingSingle, 2_200_00},
		{200_000_01, fin.FilingSingle, 2_150_00}, // one cent over is a "fraction" of $1,000
		{201_000_00, fin.FilingSingle, 2_150_00},
		{201_000_01, fin.FilingSingle, 2_100_00},
		{243_000_00, fin.FilingSingle, 50_00},
		{243_000_01, fin.FilingSingle, 0},
		{1_000_000_00, fin.FilingSingle, 0},
		{400_000_00, fin.FilingJoint, 2_200_00},
		{400_000_01, fin.FilingJoint, 2_150_00},
		{443_000_01, fin.FilingJoint, 0},
		{0, fin.FilingSingle, 2_200_00},
	}
	for _, c := range cases {
		if got := R.ChildTaxCredit(c.agi, c.fs); got != c.want {
			t.Errorf("CTC(%v, %s) = %v, want %v", c.agi, c.fs, got, c.want)
		}
	}
}

// AC8.4.
func TestQA_AC8_4_YearOneMonths(t *testing.T) {
	r := qaBaby(nil)
	p := r.Plan
	wantEq(t, "FCF1", r.FreeCashToday, C(1_104_02))
	if len(p.Months) < 12 {
		t.Fatalf("months = %d", len(p.Months))
	}
	for i, m := range p.Months[:12] {
		wantEq(t, "month index", m.Month, 25+i)
		wantEq(t, "FCF month", m.FreeCash, C(1_254_02))
	}
	wantEq(t, "lost 25", p.Months[0].LostPay, C(3_900_00))
	wantEq(t, "lost 26", p.Months[1].LostPay, C(3_900_00))
	wantEq(t, "lost 27", p.Months[2].LostPay, C(3_000_00)) // 3,900 × 10/13
	wantEq(t, "lost total", p.LostPayTotal, C(10_800_00))
	wantEq(t, "childcare 27", p.Months[2].Childcare, C(144_23)) // 1,250 × 3/13 × .5 = 144.2307
	wantEq(t, "net1", p.Months[0].Net, C(-2_882_06))
	wantEq(t, "net2", p.Months[1].Net, C(-2_882_06))
	wantEq(t, "net3", p.Months[2].Net, C(-2_126_29))
	for _, m := range p.Months[3:12] {
		wantEq(t, "net 28–36", m.Net, C(392_94))
	}
}

// AC8.5.
func TestQA_AC8_5_Fund(t *testing.T) {
	p := qaBaby(nil).Plan
	wantEq(t, "C0 (one-time share)", p.OneTimeShare, C(2_275_00))
	wantEq(t, "low month", p.LowMonth, 27)
	wantEq(t, "low k", p.LowK, 3)
	wantEq(t, "target", p.Target, C(10_165_41))
	wantEq(t, "save", p.SavePerMonth, C(423_56)) // ceil(1,016,541 / 24) = 42,355.875 → 42,356
}

// AC8.6 (engine side): the month-28 row.
func TestQA_AC8_6_AfterLeaveRow(t *testing.T) {
	r := qaBaby(nil)
	p := r.Plan
	wantEq(t, "debtPay1", r.DebtPayToday, C(495_98))
	wantEq(t, "A", p.AfterLeaveMonth, 28)
	a := p.AfterLeave
	wantEq(t, "debtPay_A", a.DebtPay, C(345_98))
	wantEq(t, "childcare_A", a.Childcare, C(625_00))
	wantEq(t, "other+ins_A", a.OtherCosts+a.Insurance, C(371_50))
	wantEq(t, "free cash A", p.FreeCashAfterLeave, C(392_94))
	sum := r.Input.Rent + r.Input.OtherEssentials + a.DebtPay + a.Childcare + a.OtherCosts + a.Insurance + p.FreeCashAfterLeave
	wantEq(t, "row total", sum, C(4_035_42))
	wantEq(t, "th + tax help", r.Input.TakeHome+r.Tax.Monthly, C(4_035_42))
}

// AC8.7.
func TestQA_AC8_7_Timeline(t *testing.T) {
	tl := qaBaby(nil).Timeline
	wantEq(t, "len", len(tl.NoFund), 37)
	wantEq(t, "(b) low", tl.LowNoFund, C(-10_165_41))
	wantEq(t, "(b) low month", tl.LowNoFundMonth, 27)
	wantEq(t, "(b) month 27", tl.NoFund[27], C(-10_165_41))
	wantEq(t, "(a) peak before one-time", tl.WithFundBeforeOneTime, C(10_165_44))
	wantEq(t, "(a) month 27", tl.WithFund[27], C(3))
	wantEq(t, "(a) month 36", tl.WithFund[36], C(3_536_49))
	for m := 1; m < len(tl.WithFund); m++ { // month 0 is the $0 start
		if tl.WithFund[m] < tl.WithFund[27] {
			t.Errorf("(a) month %d = %v below the claimed bottom", m, tl.WithFund[m])
		}
	}
}

// AC8.8.
func TestQA_AC8_8_Waterfall(t *testing.T) {
	p := qaBaby(nil).Plan
	wantEq(t, "one-time", p.OneTimeShare, C(2_275_00))
	wantEq(t, "lost", p.LostToLow, C(10_800_00))
	wantEq(t, "baby", p.BabyToLow, C(1_258_73)) // 371.50 + 371.50 + 515.73
	wantEq(t, "free cash", p.FreeCashToLow, C(3_762_06))
	wantEq(t, "tax help", p.TaxHelpToLow, C(406_26))
	wantEq(t, "total", p.OneTimeShare+p.LostToLow+p.BabyToLow-p.FreeCashToLow-p.TaxHelpToLow, p.Target)
}

// AC8.9.
func TestQA_AC8_9_Timing(t *testing.T) {
	r := qaBaby(nil)
	want := []struct {
		n                 int
		target, save, fca C
	}{
		{12, 10_615_41, 884_62, 242_94},
		{24, 10_165_41, 423_56, 392_94},
		{36, 10_165_41, 282_38, 392_94},
		{60, 9_805_41, 163_43, 512_94},
	}
	if len(r.Timing) != 4 {
		t.Fatalf("timings = %d, want 4", len(r.Timing))
	}
	for i, w := range want {
		p := r.Timing[i]
		wantEq(t, "N", p.ArrivalMonths, w.n)
		wantEq(t, "target", p.Target, C(w.target))
		wantEq(t, "save", p.SavePerMonth, C(w.save))
		wantEq(t, "fca", p.FreeCashAfterLeave, C(w.fca))
	}
	wantEq(t, "user timing", r.UserTiming, 1)
	wantEq(t, "freed monthly", r.TimingNote.FreedMonthly, C(150_00))
}

func TestQA_AC8_10_Solo(t *testing.T) {
	r := qaBaby(func(in *fin.BabyInput) { in.SharePct = 100 })
	wantEq(t, "tax help", r.Tax.Monthly, C(270_83))
	wantEq(t, "fca", r.Plan.FreeCashAfterLeave, C(-468_15))
	wantEq(t, "shortfall", r.Plan.OngoingShortfall, true)
	wantEq(t, "target", r.Plan.Target, C(17_506_26))
	wantEq(t, "save", r.Plan.SavePerMonth, C(729_43))
}

func TestQA_AC8_11_PaidLeave(t *testing.T) {
	r := qaBaby(func(in *fin.BabyInput) { in.LeavePayPct = 100 })
	wantEq(t, "lost", r.Plan.LostPayTotal, C(0))
	for _, m := range r.Plan.Months[:12] {
		if m.Net <= 0 {
			t.Errorf("net_%d = %v, want > 0", m.K, m.Net)
		}
	}
	wantEq(t, "target", r.Plan.Target, C(2_275_00))
	wantEq(t, "save", r.Plan.SavePerMonth, C(94_80)) // ceil(227,500/24) = 9,479.17 → 9,480
	wantEq(t, "low k", r.Plan.LowK, 0)
}

func TestQA_AC8_12_NoLeave(t *testing.T) {
	r := qaBaby(func(in *fin.BabyInput) { in.LeaveWeeks = 0 })
	for _, m := range r.Plan.Months[:12] {
		wantEq(t, "childcare", m.Childcare, C(625_00))
	}
	wantEq(t, "target", r.Plan.Target, C(2_275_00))
	wantEq(t, "A", r.Plan.AfterLeaveMonth, 25)
}

func TestQA_AC8_13_FSA(t *testing.T) {
	r := qaBaby(func(in *fin.BabyInput) { in.DependentCareFSA = true })
	wantEq(t, "FSA", r.Tax.FSA, C(7_500_00))
	wantEq(t, "fsaSave", r.Tax.FSASave, C(2_223_75)) // 7,500 × 29.65%
	wantEq(t, "CDCC", r.Tax.CDCC, C(0))              // max(0, 3,000 − 7,500)
	wantEq(t, "care_m", r.Tax.CareMonthly, C(92_66)) // 2,223.75 × .5 / 12 = 92.656
	wantEq(t, "fca", r.Plan.FreeCashAfterLeave, C(441_85))
	off := qaBaby(nil)
	wantEq(t, "fsaAlt", off.Tax.FSAAlt, C(2_223_75))
	wantEq(t, "cdccAlt", off.Tax.CDCCAlt, C(1_050_00))
}

func TestQA_AC8_14_ArrivingNow(t *testing.T) {
	r := qaBaby(func(in *fin.BabyInput) { in.ArrivalMonths = 0 })
	wantEq(t, "target", r.Plan.Target, C(10_615_41))
	wantEq(t, "need", r.Plan.Need, C(10_615_41))
	wantEq(t, "save", r.Plan.SavePerMonth, C(0))
	wantEq(t, "(a) month 0", r.Timeline.WithFund[0], C(-2_275_00))
	wantEq(t, "(b) month 0", r.Timeline.NoFund[0], C(-2_275_00))
	wantEq(t, "len", len(r.Timeline.WithFund), 13)
}

func TestQA_AC8_15_AlreadySaved(t *testing.T) {
	r := qaBaby(func(in *fin.BabyInput) { in.Saved = 12_000_00 })
	wantEq(t, "save", r.Plan.SavePerMonth, C(0))
	wantEq(t, "covered", r.Plan.Covered, true)
	// Boundary: exactly the target is covered, one cent less is not.
	r = qaBaby(func(in *fin.BabyInput) { in.Saved = 10_165_41 })
	wantEq(t, "covered at target", r.Plan.Covered, true)
	r = qaBaby(func(in *fin.BabyInput) { in.Saved = 10_165_40 })
	wantEq(t, "covered 1¢ short", r.Plan.Covered, false)
	wantEq(t, "save 1¢ short", r.Plan.SavePerMonth, C(1)) // ceil(1/24)
}

func TestQA_AC8_16_NoChildcare(t *testing.T) {
	r := qaBaby(func(in *fin.BabyInput) { in.Childcare = 0 })
	wantEq(t, "CDCC", r.Tax.CDCC, C(0))
	wantEq(t, "care_m", r.Tax.CareMonthly, C(0))
	for _, m := range r.Plan.Months {
		wantEq(t, "childcare", m.Childcare, C(0))
	}
	wantEq(t, "target", r.Plan.Target, C(10_152_43))
}

func TestQA_AC8_17_YearOfLeave(t *testing.T) {
	r := qaBaby(func(in *fin.BabyInput) { in.LeaveWeeks = 52 })
	p := r.Plan
	wantEq(t, "L", p.LeaveMonths, 12.0)
	for _, m := range p.Months[:12] {
		wantEq(t, "f13", m.Leave13, 13)
		wantEq(t, "childcare", m.Childcare, C(0))
	}
	wantEq(t, "A", p.AfterLeaveMonth, 37)
	wantEq(t, "months simulated", len(p.Months), 13)
	wantEq(t, "after leave month", p.AfterLeave.Month, 37)
	// Month 37: 1,254.02 − 996.50 + 135.42 (tax help still spread, PRD ruling P-1).
	wantEq(t, "fca", p.FreeCashAfterLeave, C(392_94))
	wantEq(t, "target", p.Target, C(36_859_72))
	wantEq(t, "lost", p.LostPayTotal, C(46_800_00))
}

// Clamping: the engine must normalize hostile values itself.
func TestQA_M8_EngineClamp(t *testing.T) {
	in := qaBabyDefaults()
	in.ArrivalMonths, in.LeaveWeeks = 200, 99
	in.SharePct, in.LeavePayPct = 250, -5
	in.Childcare, in.Saved = -1, 5_000_000_00
	in.Filing = "x"
	r := fin.PlanBaby(in)
	wantEq(t, "bby", r.Input.ArrivalMonths, 120)
	wantEq(t, "lvw", r.Input.LeaveWeeks, 52)
	wantEq(t, "shr", r.Input.SharePct, 100.0)
	wantEq(t, "lvp", r.Input.LeavePayPct, 0.0)
	wantEq(t, "chc", r.Input.Childcare, C(0))
	wantEq(t, "bfs", r.Input.Saved, C(1_000_000_00))
	wantEq(t, "fs", r.Input.Filing, fin.FilingSingle)
	keys := map[string]bool{}
	for _, a := range r.Adjustments {
		keys[a.Field] = true
	}
	for _, k := range []string{"bby", "lvw", "shr", "lvp", "chc", "bfs", "fs"} {
		if !keys[k] {
			t.Errorf("no adjustment reported for %s (got %v)", k, r.Adjustments)
		}
	}
	if len(r.Timeline.WithFund) != 120+12+1 || len(r.Plan.Months) != 13 {
		t.Errorf("bby=120 lvw=52: timeline %d, months %d", len(r.Timeline.WithFund), len(r.Plan.Months))
	}
}

// Structural invariants that follow from F6–F8 for any input.
func TestQA_M8_Invariants(t *testing.T) {
	for _, c := range qaBabyOracle {
		r := fin.PlanBaby(c.in)
		p := r.Plan
		var run C = -p.OneTimeShare
		low := run
		for _, m := range p.Months[:12] {
			if m.Net != m.FreeCash-m.LostPay-m.BabyCosts+m.TaxHelp {
				t.Errorf("%s: net_%d not F6", c.name, m.K)
			}
			run += m.Net
			low = min(low, run)
		}
		if want := max(0, -low); p.Target != want {
			t.Errorf("%s: target %v, want max(0, −min C) = %v", c.name, p.Target, want)
		}
		if p.OneTimeShare+p.LostToLow+p.BabyToLow-p.FreeCashToLow-p.TaxHelpToLow != p.Target && p.Target > 0 {
			t.Errorf("%s: waterfall does not sum to target", c.name)
		}
		if n := p.ArrivalMonths; n > 0 {
			if C(n)*p.SavePerMonth < p.Need || C(n)*(p.SavePerMonth-1) >= p.Need && p.Need > 0 {
				t.Errorf("%s: save %v is not ceil(%v/%d)", c.name, p.SavePerMonth, p.Need, n)
			}
			if got := r.Timeline.WithFundBeforeOneTime; got != c.in.Saved+C(n)*p.SavePerMonth {
				t.Errorf("%s: (a) before one-time %v", c.name, got)
			}
		}
		if p.ArrivalMonths > 0 {
			for m := p.ArrivalMonths; m < len(r.Timeline.WithFund); m++ {
				if r.Timeline.WithFund[m] < 0 {
					t.Errorf("%s: saving the fund still dips below $0 at month %d (%v)", c.name, m, r.Timeline.WithFund[m])
					break
				}
			}
		}
	}
}

type babyWant struct {
	target, need, save, fca, lost C
	lowK, after                   int
	ctcM, careM                   C
}

// TestQA_M8_ReferenceModel compares the engine with QA's independent model
// on edge and random scenarios (debts with payoffs inside the saving period
// and inside year one, every share/leave/FSA/filing combination).
func TestQA_M8_ReferenceModel(t *testing.T) {
	for _, c := range qaBabyOracle {
		r := fin.PlanBaby(c.in)
		p := r.Plan
		w := c.want
		got := babyWant{p.Target, p.Need, p.SavePerMonth, p.FreeCashAfterLeave, p.LostPayTotal, p.LowK, p.AfterLeaveMonth, r.Tax.CTCMonthly, r.Tax.CareMonthly}
		if got != w {
			t.Errorf("%s:\n got  %+v\n want %+v", c.name, got, w)
		}
	}
}

var qaBabyOracle = []struct {
	name string
	in   fin.BabyInput
	want babyWant
}{
	{"shr=0", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 0, Saved: 0, DependentCareFSA: false},
		babyWant{target: 703794, need: 703794, save: 29325, fca: 125402, lost: 1080000, lowK: 3, after: 28, ctcM: 0, careM: 0}},
	{"th=2500 (AC1.3)", fin.BabyInput{TakeHome: 250000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1955203, need: 1955203, save: 81467, fca: -100706, lost: 692308, lowK: 12, after: 28, ctcM: 9167, careM: 4375}},
	{"no debts", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: []fin.Debt{}, AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 912747, need: 912747, save: 38032, fca: 73892, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 4375}},
	{"agi=0", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 0, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1010916, need: 1010916, save: 42122, fca: 41169, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 6250}},
	{"N=120 lvw=52", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 120, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 52, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 3270796, need: 3270796, save: 27257, fca: 73892, lost: 4680000, lowK: 12, after: 133, ctcM: 9167, careM: 4375}},
	{"N=1", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 1, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1061541, need: 1061541, save: 1061541, fca: 24294, lost: 1080000, lowK: 3, after: 5, ctcM: 9167, careM: 4375}},
	{"N=10 car payoff in yr1", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 10, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1061541, need: 1061541, save: 106155, fca: 24294, lost: 1080000, lowK: 3, after: 14, ctcM: 9167, careM: 4375}},
	{"N=48 card payoff in yr1", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 48, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1016541, need: 1016541, save: 21178, fca: 39294, lost: 1080000, lowK: 3, after: 52, ctcM: 9167, careM: 4375}},
	{"lvw=1", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 1, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 263783, need: 263783, save: 10991, fca: 39294, lost: 90000, lowK: 1, after: 26, ctcM: 9167, careM: 4375}},
	{"lvw=13 (L=3 exactly)", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 13, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1092118, need: 1092118, save: 45505, fca: 39294, lost: 1170000, lowK: 3, after: 28, ctcM: 9167, careM: 4375}},
	{"lvw=51", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 51, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 3610395, need: 3610395, save: 150434, fca: 39294, lost: 4590000, lowK: 12, after: 37, ctcM: 9167, careM: 4375}},
	{"agi=210k j dcf", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 21000000, Filing: fin.FilingJoint, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: true},
		babyWant{target: 1001868, need: 1001868, save: 41745, fca: 44185, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 9266}},
	{"chc=100 (FSA<limit)", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 10000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1011147, need: 1011147, save: 42132, fca: 94169, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 1750}},
	{"chc=100 dcf", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 10000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: true},
		babyWant{target: 1011948, need: 1011948, save: 42165, fca: 93902, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 1483}},
	{"chc=250 dcf (FSA=3000 exactly)", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 25000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: true},
		babyWant{target: 1007010, need: 1007010, save: 41959, fca: 88625, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 3706}},
	{"lvp=50", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 50, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 476541, need: 476541, save: 19856, fca: 39294, lost: 540000, lowK: 3, after: 28, ctcM: 9167, careM: 4375}},
	{"lvp=33 shr=67", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 33, SharePct: 67, Saved: 0, DependentCareFSA: false},
		babyWant{target: 766476, need: 766476, save: 31937, fca: 10017, lost: 723600, lowK: 3, after: 28, ctcM: 12283, careM: 5863}},
	{"bfs=5000", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 500000, DependentCareFSA: false},
		babyWant{target: 1016541, need: 516541, save: 21523, fca: 39294, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 4375}},
	{"bfs=10165.41 exact", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 1016541, DependentCareFSA: false},
		babyWant{target: 1016541, need: 0, save: 0, fca: 39294, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 4375}},
	{"bfs=10165.40", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 1016540, DependentCareFSA: false},
		babyWant{target: 1016541, need: 1, save: 1, fca: 39294, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 4375}},
	{"N=0 shr=100 lvw=52", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 0, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 52, LeavePayPct: 0, SharePct: 100, Saved: 0, DependentCareFSA: false},
		babyWant{target: 4376780, need: 4376780, save: 0, fca: -61815, lost: 4680000, lowK: 12, after: 13, ctcM: 18333, careM: 8750}},
	{"agi=200001 s", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 20000100, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1022793, need: 1022793, save: 42617, fca: 37210, lost: 1080000, lowK: 3, after: 28, ctcM: 8958, careM: 2500}},
	{"agi=243001 s CTC 0", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 24300100, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: true},
		babyWant{target: 1029369, need: 1029369, save: 42891, fca: 35018, lost: 1080000, lowK: 3, after: 28, ctcM: 0, careM: 9266}},
	{"agi=400001 j", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 40000100, Filing: fin.FilingJoint, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1022793, need: 1022793, save: 42617, fca: 37210, lost: 1080000, lowK: 3, after: 28, ctcM: 8958, careM: 2500}},
	{"agi=15001", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 1500100, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 125000, OtherCosts: 50000, Insurance: 24300, OneTime: 455000, LeaveWeeks: 12, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1011291, need: 1011291, save: 42138, fca: 41044, lost: 1080000, lowK: 3, after: 28, ctcM: 9167, careM: 6125}},
	{"max everything", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 100000000, Filing: fin.FilingSingle, ArrivalMonths: 120, Childcare: 1000000, OtherCosts: 500000, Insurance: 300000, OneTime: 10000000, LeaveWeeks: 52, LeavePayPct: 0, SharePct: 100, Saved: 0, DependentCareFSA: true},
		babyWant{target: 22137628, need: 22137628, save: 184481, fca: -1621469, lost: 4680000, lowK: 12, after: 133, ctcM: 0, careM: 18531}},
	{"all zero costs", fin.BabyInput{TakeHome: 390000, Rent: 140000, OtherEssentials: 90000, Debts: fin.DefaultDebts(), AGI: 6000000, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 0, OtherCosts: 0, Insurance: 0, OneTime: 0, LeaveWeeks: 0, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 0, need: 0, save: 0, fca: 134569, lost: 0, lowK: 0, after: 25, ctcM: 9167, careM: 0}},
	{"random 0", fin.BabyInput{TakeHome: 170400, Rent: 112600, OtherEssentials: 50100, Debts: []fin.Debt{}, AGI: 11462900, Filing: fin.FilingSingle, ArrivalMonths: 28, Childcare: 57100, OtherCosts: 75400, Insurance: 10400, OneTime: 1108700, LeaveWeeks: 47, LeavePayPct: 0, SharePct: 100, Saved: 0, DependentCareFSA: false},
		babyWant{target: 3679974, need: 3679974, save: 131428, fca: -111867, lost: 1848185, lowK: 12, after: 40, ctcM: 18333, careM: 5000}},
	{"random 1", fin.BabyInput{TakeHome: 609700, Rent: 81400, OtherEssentials: 146600, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 837900, APR: 24.65, MinPayment: 19012}}, AGI: 8151600, Filing: fin.FilingJoint, ArrivalMonths: 83, Childcare: 287200, OtherCosts: 55800, Insurance: 42900, OneTime: 361100, LeaveWeeks: 28, LeavePayPct: 60, SharePct: 0, Saved: 523100, DependentCareFSA: true},
		babyWant{target: 0, need: 0, save: 0, fca: 362688, lost: 1575840, lowK: 0, after: 91, ctcM: 0, careM: 0}},
	{"random 2", fin.BabyInput{TakeHome: 225900, Rent: 155600, OtherEssentials: 19800, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 1260900, APR: 13.78, MinPayment: 20179}}, AGI: 43484600, Filing: fin.FilingJoint, ArrivalMonths: 45, Childcare: 140800, OtherCosts: 61800, Insurance: 27000, OneTime: 1322300, LeaveWeeks: 2, LeavePayPct: 100, SharePct: 100, Saved: 409000, DependentCareFSA: false},
		babyWant{target: 3543663, need: 3134663, save: 69660, fca: -190529, lost: 0, lowK: 12, after: 47, ctcM: 3750, careM: 5000}},
	{"random 3", fin.BabyInput{TakeHome: 783200, Rent: 118500, OtherEssentials: 16300, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 955900, APR: 7.87, MinPayment: 10269}, {Type: fin.DebtCard, Balance: 85000, APR: 27.08, MinPayment: 14018}}, AGI: 35136400, Filing: fin.FilingSingle, ArrivalMonths: 109, Childcare: 95300, OtherCosts: 88700, Insurance: 10300, OneTime: 622700, LeaveWeeks: 17, LeavePayPct: 100, SharePct: 50, Saved: 532900, DependentCareFSA: true},
		babyWant{target: 311350, need: 0, save: 0, fca: 550247, lost: 0, lowK: 0, after: 114, ctcM: 0, careM: 9266}},
	{"random 4", fin.BabyInput{TakeHome: 587500, Rent: 100200, OtherEssentials: 33400, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 1159800, APR: 27.99, MinPayment: 31152}, {Type: fin.DebtCard, Balance: 1008000, APR: 26, MinPayment: 31040}}, AGI: 14037300, Filing: fin.FilingJoint, ArrivalMonths: 59, Childcare: 155400, OtherCosts: 27600, Insurance: 57000, OneTime: 359800, LeaveWeeks: 43, LeavePayPct: 60, SharePct: 0, Saved: 0, DependentCareFSA: true},
		babyWant{target: 0, need: 0, save: 0, fca: 422748, lost: 2331923, lowK: 0, after: 70, ctcM: 0, careM: 0}},
	{"random 5", fin.BabyInput{TakeHome: 322800, Rent: 232300, OtherEssentials: 147000, Debts: []fin.Debt{}, AGI: 39165000, Filing: fin.FilingJoint, ArrivalMonths: 40, Childcare: 87000, OtherCosts: 67100, Insurance: 51100, OneTime: 648200, LeaveWeeks: 41, LeavePayPct: 100, SharePct: 40, Saved: 0, DependentCareFSA: false},
		babyWant{target: 1480982, need: 1480982, save: 37025, fca: -129247, lost: 0, lowK: 12, after: 51, ctcM: 7333, careM: 2000}},
	{"random 6", fin.BabyInput{TakeHome: 769100, Rent: 19200, OtherEssentials: 22400, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 1480900, APR: 23.9, MinPayment: 50395}, {Type: fin.DebtCard, Balance: 603000, APR: 8.98, MinPayment: 12012}, {Type: fin.DebtCard, Balance: 844800, APR: 20.21, MinPayment: 19328}}, AGI: 35666400, Filing: fin.FilingSingle, ArrivalMonths: 19, Childcare: 257000, OtherCosts: 16300, Insurance: 43200, OneTime: 977100, LeaveWeeks: 4, LeavePayPct: 100, SharePct: 75, Saved: 1952600, DependentCareFSA: true},
		babyWant{target: 732825, need: 0, save: 0, fca: 422288, lost: 0, lowK: 0, after: 21, ctcM: 0, careM: 13898}},
	{"random 7", fin.BabyInput{TakeHome: 708400, Rent: 219900, OtherEssentials: 54600, Debts: []fin.Debt{}, AGI: 45640200, Filing: fin.FilingSingle, ArrivalMonths: 98, Childcare: 262500, OtherCosts: 34800, Insurance: 11400, OneTime: 480800, LeaveWeeks: 27, LeavePayPct: 25, SharePct: 75, Saved: 10600, DependentCareFSA: false},
		babyWant{target: 1130400, need: 1119800, save: 11427, fca: 206125, lost: 3310408, lowK: 6, after: 106, ctcM: 0, careM: 3750}},
	{"random 8", fin.BabyInput{TakeHome: 456300, Rent: 66100, OtherEssentials: 110400, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 1388900, APR: 26.17, MinPayment: 56690}, {Type: fin.DebtCard, Balance: 1007700, APR: 8.14, MinPayment: 15136}}, AGI: 3036900, Filing: fin.FilingSingle, ArrivalMonths: 99, Childcare: 217200, OtherCosts: 94000, Insurance: 0, OneTime: 981300, LeaveWeeks: 20, LeavePayPct: 100, SharePct: 0, Saved: 366500, DependentCareFSA: true},
		babyWant{target: 0, need: 0, save: 0, fca: 279800, lost: 0, lowK: 0, after: 105, ctcM: 0, careM: 0}},
	{"random 9", fin.BabyInput{TakeHome: 220100, Rent: 199000, OtherEssentials: 14100, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 1448500, APR: 23.23, MinPayment: 32541}}, AGI: 48701800, Filing: fin.FilingSingle, ArrivalMonths: 97, Childcare: 218100, OtherCosts: 78400, Insurance: 12800, OneTime: 210300, LeaveWeeks: 42, LeavePayPct: 100, SharePct: 100, Saved: 541000, DependentCareFSA: true},
		babyWant{target: 1702822, need: 1161822, save: 11978, fca: -283769, lost: 0, lowK: 12, after: 108, ctcM: 0, careM: 18531}},
	{"random 10", fin.BabyInput{TakeHome: 700200, Rent: 152900, OtherEssentials: 89700, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 1178000, APR: 12.76, MinPayment: 33426}}, AGI: 3722000, Filing: fin.FilingSingle, ArrivalMonths: 115, Childcare: 211900, OtherCosts: 46200, Insurance: 12300, OneTime: 406100, LeaveWeeks: 14, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: false},
		babyWant{target: 976849, need: 976849, save: 8495, fca: 336317, lost: 2262185, lowK: 3, after: 120, ctcM: 9167, careM: 4750}},
	{"random 11", fin.BabyInput{TakeHome: 337500, Rent: 27600, OtherEssentials: 6400, Debts: []fin.Debt{}, AGI: 41136600, Filing: fin.FilingSingle, ArrivalMonths: 110, Childcare: 135300, OtherCosts: 7200, Insurance: 52600, OneTime: 389900, LeaveWeeks: 17, LeavePayPct: 100, SharePct: 40, Saved: 0, DependentCareFSA: true},
		babyWant{target: 155960, need: 155960, save: 1418, fca: 232873, lost: 0, lowK: 0, after: 115, ctcM: 0, careM: 7413}},
	{"random 12", fin.BabyInput{TakeHome: 532500, Rent: 22100, OtherEssentials: 137900, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 1333000, APR: 16.67, MinPayment: 28718}, {Type: fin.DebtCard, Balance: 164500, APR: 3.97, MinPayment: 23044}, {Type: fin.DebtCard, Balance: 590400, APR: 17.34, MinPayment: 30031}}, AGI: 7349500, Filing: fin.FilingJoint, ArrivalMonths: 83, Childcare: 264600, OtherCosts: 10000, Insurance: 6200, OneTime: 659600, LeaveWeeks: 46, LeavePayPct: 60, SharePct: 0, Saved: 0, DependentCareFSA: false},
		babyWant{target: 0, need: 0, save: 0, fca: 372500, lost: 2261077, lowK: 0, after: 95, ctcM: 0, careM: 0}},
	{"random 13", fin.BabyInput{TakeHome: 191400, Rent: 221400, OtherEssentials: 3000, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 310600, APR: 11.4, MinPayment: 27051}, {Type: fin.DebtCard, Balance: 419200, APR: 3.08, MinPayment: 24176}, {Type: fin.DebtCard, Balance: 1333800, APR: 22.54, MinPayment: 30553}}, AGI: 20469300, Filing: fin.FilingSingle, ArrivalMonths: 11, Childcare: 96800, OtherCosts: 17000, Insurance: 41600, OneTime: 795600, LeaveWeeks: 30, LeavePayPct: 25, SharePct: 75, Saved: 0, DependentCareFSA: true},
		babyWant{target: 3132435, need: 3132435, save: 284767, fca: -154017, lost: 993808, lowK: 12, after: 19, ctcM: 12188, careM: 13898}},
	{"random 14", fin.BabyInput{TakeHome: 692200, Rent: 199300, OtherEssentials: 31700, Debts: []fin.Debt{{Type: fin.DebtCard, Balance: 1294600, APR: 18.63, MinPayment: 35199}, {Type: fin.DebtCard, Balance: 703000, APR: 28.53, MinPayment: 45614}}, AGI: 2982100, Filing: fin.FilingSingle, ArrivalMonths: 24, Childcare: 121500, OtherCosts: 22200, Insurance: 5900, OneTime: 948900, LeaveWeeks: 47, LeavePayPct: 0, SharePct: 50, Saved: 0, DependentCareFSA: true},
		babyWant{target: 3257280, need: 3257280, save: 135720, fca: 369634, lost: 7507708, lowK: 11, after: 36, ctcM: 9167, careM: 9266}},
	{"random 15", fin.BabyInput{TakeHome: 847400, Rent: 76100, OtherEssentials: 14000, Debts: []fin.Debt{}, AGI: 34465200, Filing: fin.FilingJoint, ArrivalMonths: 76, Childcare: 27800, OtherCosts: 69100, Insurance: 24000, OneTime: 661500, LeaveWeeks: 7, LeavePayPct: 25, SharePct: 100, Saved: 0, DependentCareFSA: false},
		babyWant{target: 661500, need: 661500, save: 8704, fca: 659733, lost: 1026658, lowK: 0, after: 79, ctcM: 18333, careM: 5000}},
}

// AC8.21 (ruling P-4): th 2,500, bby 0. Hand: k* = 12; lost = 3,900·(13+13+10)/13 × (2,500/3,900)
// = 2,500 × 36/13 = 6,923.08; baby = 2×371.50 + 515.73 + 9×996.50 = 10,227.23;
// Σ FCF = 12 × (2,500 − 2,300 − 495.98) = −3,551.76 (the car loan runs to
// month 22, so months 1–12 all carry $495.98); tax = 12 × 135.42 = 1,625.04.
func TestQA_AC8_21_WaterfallShortfall(t *testing.T) {
	r := qaBaby(func(in *fin.BabyInput) { in.TakeHome, in.ArrivalMonths = 2_500_00, 0 })
	p := r.Plan
	wantEq(t, "k*", p.LowK, 12)
	wantEq(t, "target", p.Target, C(21_352_03))
	wantEq(t, "one-time", p.OneTimeShare, C(2_275_00))
	wantEq(t, "lost", p.LostToLow, C(6_923_08))
	wantEq(t, "baby", p.BabyToLow, C(10_227_23))
	wantEq(t, "Σ FCF", p.FreeCashToLow, C(-3_551_76))
	wantEq(t, "tax", p.TaxHelpToLow, C(1_625_04))
	wantEq(t, "sum", p.OneTimeShare+p.LostToLow+p.BabyToLow-p.FreeCashToLow-p.TaxHelpToLow, p.Target)
}

// AC8.9 / AC8.17 (ruling P-2): A₁₂ = 16, A₃₆ = 40, car (payoff 22) freed, D = $150;
// with lvw = 52, A₁₂ = 25 > 22, so nothing is freed.
func TestQA_AC8_9_17_TimingNote(t *testing.T) {
	n := qaBaby(nil).TimingNote
	wantEq(t, "freed", len(n.FreedDebts), 1)
	if len(n.FreedDebts) == 1 {
		wantEq(t, "freed debt", n.FreedDebts[0], 2)
	}
	wantEq(t, "D", n.FreedMonthly, C(150_00))
	wantEq(t, "show", n.ShowFreed(), true)
	n = qaBaby(func(in *fin.BabyInput) { in.LeaveWeeks = 52 }).TimingNote
	wantEq(t, "lvw52 show", n.ShowFreed(), false)
	n = qaBaby(func(in *fin.BabyInput) { in.Saved = 12_000_00 }).TimingNote
	wantEq(t, "covered", n.Covered, true)
}
