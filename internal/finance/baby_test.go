package finance

import (
	"math"
	"testing"
)

// babyWith returns the PRD §5.8 AC defaults with mod applied.
func babyWith(mod func(*BabyInput)) BabyResult {
	in := DefaultBabyInput()
	if mod != nil {
		mod(&in)
	}
	return PlanBaby(in)
}

func TestBabyDefaultsNoAdjustments(t *testing.T) {
	r := babyWith(nil)
	if len(r.Adjustments) != 0 {
		t.Fatalf("defaults produced adjustments: %v", r.Adjustments)
	}
}

// AC8.1 Tax help.
func TestBabyAC8_1_TaxHelp(t *testing.T) {
	r := babyWith(nil)
	eq(t, "rate", r.Tax.RatePct, 35)
	eq(t, "CDCC", r.Tax.CDCC, Cents(1_050_00))
	eq(t, "CTC", r.Tax.CTC, Cents(2_200_00))
	eq(t, "ctc_m", r.Tax.CTCMonthly, Cents(91_67))
	eq(t, "care_m", r.Tax.CareMonthly, Cents(43_75))
	eq(t, "tax help", r.Tax.Monthly, Cents(135_42))
}

// AC8.2 Credit rate schedule.
func TestBabyAC8_2_CareCreditRate(t *testing.T) {
	tests := []struct {
		agi  Cents
		fs   FilingStatus
		want int
	}{
		{0, FilingSingle, 50},
		{15_000_00, FilingSingle, 50},
		{15_000_01, FilingSingle, 49},
		{16_000_00, FilingSingle, 49},
		{43_000_00, FilingSingle, 36},
		{43_000_01, FilingSingle, 35},
		{75_000_00, FilingSingle, 35},
		{80_000_00, FilingSingle, 32},
		{103_000_00, FilingSingle, 21},
		{103_000_01, FilingSingle, 20},
		{1_000_000_00, FilingSingle, 20},
		{80_000_00, FilingJoint, 35},
		{150_000_00, FilingJoint, 35},
		{160_000_00, FilingJoint, 32},
		{206_000_00, FilingJoint, 21},
		{206_000_01, FilingJoint, 20},
		{-5, FilingSingle, 50},                  // clamped to 0
		{MaxCents, FilingJoint, 20},             // clamped to MaxAGI
		{43_000_00, FilingStatus("x"), 36},      // unknown → single thresholds
		{100_000_00, FilingStatus(""), 35 - 13}, // (100,000 − 75,000)/2,000 = 12.5 → 13
	}
	for _, tc := range tests {
		if got := Baby2026.CareCreditRate(tc.agi, tc.fs); got != tc.want {
			t.Errorf("rate(%v, %q) = %d, want %d", tc.agi, tc.fs, got, tc.want)
		}
	}
}

// AC8.3 CTC phase-out.
func TestBabyAC8_3_ChildTaxCredit(t *testing.T) {
	tests := []struct {
		agi  Cents
		fs   FilingStatus
		want Cents
	}{
		{60_000_00, FilingSingle, 2_200_00},
		{200_000_00, FilingSingle, 2_200_00},
		{200_000_01, FilingSingle, 2_150_00}, // a fraction of $1,000 counts
		{210_000_00, FilingSingle, 1_700_00},
		{210_000_00, FilingJoint, 2_200_00},
		{244_000_00, FilingSingle, 0},
		{1_000_000_00, FilingSingle, 0}, // never negative
		{400_000_00, FilingJoint, 2_200_00},
		{401_000_00, FilingJoint, 2_150_00},
		{0, FilingSingle, 2_200_00},
	}
	for _, tc := range tests {
		if got := Baby2026.ChildTaxCredit(tc.agi, tc.fs); got != tc.want {
			t.Errorf("CTC(%v, %q) = %v, want %v", tc.agi, tc.fs, got, tc.want)
		}
	}
}

// AC8.4 Year-one months.
func TestBabyAC8_4_YearOneMonths(t *testing.T) {
	r := babyWith(nil)
	eq(t, "FCF1", r.FreeCashToday, Cents(1_104_02))
	p := r.Plan
	if len(p.Months) != 12 {
		t.Fatalf("len(Months) = %d, want 12", len(p.Months))
	}
	for _, m := range p.Months {
		eq(t, "FCF month", m.FreeCash, Cents(1_254_02))
	}
	eq(t, "month index", p.Months[0].Month, 25)
	wantLost := []Cents{3_900_00, 3_900_00, 3_000_00}
	for k, w := range wantLost {
		eq(t, "lost", p.Months[k].LostPay, w)
	}
	for _, m := range p.Months[3:] {
		eq(t, "lost after leave", m.LostPay, Cents(0))
	}
	eq(t, "LostPayTotal", p.LostPayTotal, Cents(10_800_00))
	eq(t, "childcare m27", p.Months[2].Childcare, Cents(144_23))
	eq(t, "net1", p.Months[0].Net, Cents(-2_882_06))
	eq(t, "net2", p.Months[1].Net, Cents(-2_882_06))
	eq(t, "net3", p.Months[2].Net, Cents(-2_126_29))
	for _, m := range p.Months[3:] {
		eq(t, "net 28–36", m.Net, Cents(392_94))
	}
	if f := p.Months[2].LeaveFraction(); math.Abs(f-10.0/13) > 1e-12 {
		t.Errorf("f3 = %v, want 10/13", f)
	}
	if math.Abs(p.LeaveMonths-2.7692) > 0.0001 {
		t.Errorf("L = %v, want 2.7692", p.LeaveMonths)
	}
}

// AC8.5 Baby-ready fund.
func TestBabyAC8_5_Fund(t *testing.T) {
	p := babyWith(nil).Plan
	eq(t, "OneTimeShare (−C0)", p.OneTimeShare, Cents(2_275_00))
	eq(t, "LowMonth", p.LowMonth, 27)
	eq(t, "LowK", p.LowK, 3)
	eq(t, "Target", p.Target, Cents(10_165_41))
	eq(t, "Target whole", p.Target.WholeDollars(), "$10,165")
	eq(t, "Save", p.SavePerMonth, Cents(423_56))
	eq(t, "Covered", p.Covered, false)
}

// AC8.6 Chart 1 (the engine's month A line items).
func TestBabyAC8_6_AfterLeaveMonth(t *testing.T) {
	r := babyWith(nil)
	p := r.Plan
	eq(t, "DebtPayToday", r.DebtPayToday, Cents(495_98))
	eq(t, "A", p.AfterLeaveMonth, 28)
	a := p.AfterLeave
	eq(t, "debtPay_A", a.DebtPay, Cents(345_98))
	eq(t, "childcare_A", a.Childcare, Cents(625_00))
	eq(t, "other+ins_A", a.OtherCosts+a.Insurance, Cents(371_50))
	eq(t, "free cash A", p.FreeCashAfterLeave, Cents(392_94))
	in := r.Input
	sum := in.Rent + in.OtherEssentials + a.DebtPay + a.Childcare + a.OtherCosts + a.Insurance + p.FreeCashAfterLeave
	eq(t, "row total", sum, Cents(4_035_42))
	eq(t, "row total = th + help", sum, in.TakeHome+r.Tax.Monthly)
}

// AC8.7 Chart 2 series.
func TestBabyAC8_7_Timeline(t *testing.T) {
	r := babyWith(nil)
	tl := r.Timeline
	eq(t, "len", len(tl.WithFund), 37)
	eq(t, "(b) at 27", tl.NoFund[27], Cents(-10_165_41))
	eq(t, "(b) low", tl.LowNoFund, Cents(-10_165_41))
	eq(t, "(b) low month", tl.LowNoFundMonth, 27)
	eq(t, "(a) peak before one-time", tl.WithFundBeforeOneTime, Cents(10_165_44))
	eq(t, "(a) at 27", tl.WithFund[27], Cents(3))
	eq(t, "(a) at 36", tl.WithFund[36], Cents(3_536_49))
	low := tl.WithFund[24]
	for _, v := range tl.WithFund[24:] {
		low = minCents(low, v)
	}
	eq(t, "(a) bottom", low, Cents(3))
	for m := 0; m < 24; m++ {
		eq(t, "(b) before arrival", tl.NoFund[m], Cents(0))
	}
}

// AC8.8 Chart 3 waterfall.
func TestBabyAC8_8_Waterfall(t *testing.T) {
	p := babyWith(nil).Plan
	eq(t, "one-time", p.OneTimeShare, Cents(2_275_00))
	eq(t, "lost", p.LostToLow, Cents(10_800_00))
	eq(t, "baby", p.BabyToLow, Cents(1_258_73))
	eq(t, "free cash", p.FreeCashToLow, Cents(3_762_06))
	eq(t, "tax help", p.TaxHelpToLow, Cents(406_26))
	eq(t, "total", p.OneTimeShare+p.LostToLow+p.BabyToLow-p.FreeCashToLow-p.TaxHelpToLow, p.Target)
}

// AC8.9 Timing.
func TestBabyAC8_9_Timing(t *testing.T) {
	r := babyWith(nil)
	want := []struct {
		n                 int
		target, save, fca Cents
	}{
		{12, 10_615_41, 884_62, 242_94},
		{24, 10_165_41, 423_56, 392_94},
		{36, 10_165_41, 282_38, 392_94},
		{60, 9_805_41, 163_43, 512_94},
	}
	if len(r.Timing) != len(want) {
		t.Fatalf("len(Timing) = %d, want %d", len(r.Timing), len(want))
	}
	for i, w := range want {
		p := r.Timing[i]
		eq(t, "N", p.ArrivalMonths, w.n)
		eq(t, "target", p.Target, w.target)
		eq(t, "save", p.SavePerMonth, w.save)
		eq(t, "free cash after leave", p.FreeCashAfterLeave, w.fca)
	}
	eq(t, "UserTiming", r.UserTiming, 1)
	note := r.TimingNote
	eq(t, "note from", note.From, 0)
	eq(t, "note to", note.To, 2)
	if len(note.FreedDebts) != 1 || note.FreedDebts[0] != 2 {
		t.Errorf("FreedDebts = %v, want [2] (car loan)", note.FreedDebts)
	}
	eq(t, "freed", note.FreedMonthly, Cents(150_00))
}

func TestBabyTimingIncludesUserN(t *testing.T) {
	for _, n := range []int{0, 1, 18, 24, 59, 61, 120} {
		r := babyWith(func(in *BabyInput) { in.ArrivalMonths = n })
		var ns []int
		for _, p := range r.Timing {
			ns = append(ns, p.ArrivalMonths)
		}
		if r.Timing[r.UserTiming].ArrivalMonths != n {
			t.Errorf("N=%d: user timing points at %d", n, r.Timing[r.UserTiming].ArrivalMonths)
		}
		wantLen := 5
		if n == 12 || n == 24 || n == 36 || n == 60 {
			wantLen = 4
		}
		if len(ns) != wantLen {
			t.Errorf("N=%d: timings %v", n, ns)
		}
		for i := 1; i < len(ns); i++ {
			if ns[i] <= ns[i-1] {
				t.Errorf("N=%d: timings not sorted: %v", n, ns)
			}
		}
	}
}

// AC8.10 Solo costs.
func TestBabyAC8_10_Solo(t *testing.T) {
	p := babyWith(func(in *BabyInput) { in.SharePct = 100 })
	eq(t, "tax help", p.Tax.Monthly, Cents(270_83))
	eq(t, "free cash after leave", p.Plan.FreeCashAfterLeave, Cents(-468_15))
	eq(t, "ongoing shortfall", p.Plan.OngoingShortfall, true)
	eq(t, "target", p.Plan.Target, Cents(17_506_26))
	eq(t, "save", p.Plan.SavePerMonth, Cents(729_43))
	eq(t, "low month", p.Plan.LowMonth, 36)
}

// AC8.11 Paid leave.
func TestBabyAC8_11_PaidLeave(t *testing.T) {
	p := babyWith(func(in *BabyInput) { in.LeavePayPct = 100 }).Plan
	eq(t, "lost", p.LostPayTotal, Cents(0))
	for _, m := range p.Months {
		if m.Net <= 0 {
			t.Errorf("net_%d = %v, want > 0", m.K, m.Net)
		}
	}
	eq(t, "target", p.Target, Cents(2_275_00))
	eq(t, "save", p.SavePerMonth, Cents(94_80))
	eq(t, "low k (C0)", p.LowK, 0)
}

// AC8.12 No leave.
func TestBabyAC8_12_NoLeave(t *testing.T) {
	p := babyWith(func(in *BabyInput) { in.LeaveWeeks = 0 }).Plan
	for _, m := range p.Months {
		eq(t, "childcare", m.Childcare, Cents(625_00))
		eq(t, "lost", m.LostPay, Cents(0))
	}
	eq(t, "target", p.Target, Cents(2_275_00))
	eq(t, "A", p.AfterLeaveMonth, 25)
}

// AC8.13 FSA.
func TestBabyAC8_13_FSA(t *testing.T) {
	r := babyWith(func(in *BabyInput) { in.DependentCareFSA = true })
	eq(t, "FSA", r.Tax.FSA, Cents(7_500_00))
	eq(t, "fsaSave", r.Tax.FSASave, Cents(2_223_75))
	eq(t, "CDCC", r.Tax.CDCC, Cents(0))
	eq(t, "care_m", r.Tax.CareMonthly, Cents(92_66))
	eq(t, "free cash after leave", r.Plan.FreeCashAfterLeave, Cents(441_85))
	off := babyWith(nil)
	eq(t, "fsaAlt", off.Tax.FSAAlt, Cents(2_223_75))
	eq(t, "fsaAlt whole", off.Tax.FSAAlt.WholeDollars(), "$2,224")
	eq(t, "cdccAlt", off.Tax.CDCCAlt, Cents(1_050_00))
	eq(t, "FSA off", off.Tax.FSA, Cents(0))
	// FSA limited by actual childcare spending.
	small := babyWith(func(in *BabyInput) { in.DependentCareFSA, in.Childcare = true, 200_00 })
	eq(t, "small FSA", small.Tax.FSA, Cents(2_400_00))
	eq(t, "small CDCC (FSA covers all)", small.Tax.CDCC, Cents(0))
}

// AC8.14 Arriving now.
func TestBabyAC8_14_Now(t *testing.T) {
	r := babyWith(func(in *BabyInput) { in.ArrivalMonths = 0 })
	p := r.Plan
	eq(t, "target", p.Target, Cents(10_615_41))
	eq(t, "need", p.Need, Cents(10_615_41))
	eq(t, "need whole", p.Need.WholeDollars(), "$10,615")
	eq(t, "save", p.SavePerMonth, Cents(0))
	eq(t, "timeline len", len(r.Timeline.WithFund), 13)
	eq(t, "(a) month 0", r.Timeline.WithFund[0], Cents(-2_275_00))
	eq(t, "(b) month 0", r.Timeline.NoFund[0], Cents(-2_275_00))
	eq(t, "first month", p.Months[0].Month, 1)
}

// AC8.15 Already saved.
func TestBabyAC8_15_AlreadySaved(t *testing.T) {
	r := babyWith(func(in *BabyInput) { in.Saved = 12_000_00 })
	eq(t, "save", r.Plan.SavePerMonth, Cents(0))
	eq(t, "covered", r.Plan.Covered, true)
	eq(t, "need", r.Plan.Need, Cents(0))
	// The fund (a) and no-fund (b) lines coincide; neither dips below 0.
	for m := range r.Timeline.WithFund {
		eq(t, "a == b", r.Timeline.WithFund[m], r.Timeline.NoFund[m])
	}
	if r.Timeline.LowNoFund < 0 {
		t.Errorf("low (b) = %v, want ≥ 0", r.Timeline.LowNoFund)
	}
}

// AC8.16 No childcare.
func TestBabyAC8_16_NoChildcare(t *testing.T) {
	r := babyWith(func(in *BabyInput) { in.Childcare = 0 })
	eq(t, "CDCC", r.Tax.CDCC, Cents(0))
	eq(t, "care_m", r.Tax.CareMonthly, Cents(0))
	eq(t, "fsaAlt", r.Tax.FSAAlt, Cents(0))
	for _, m := range r.Plan.Months {
		eq(t, "childcare", m.Childcare, Cents(0))
	}
}

// AC8.17 Year of leave.
func TestBabyAC8_17_YearOfLeave(t *testing.T) {
	p := babyWith(func(in *BabyInput) { in.LeaveWeeks = 52 }).Plan
	if p.LeaveMonths != 12 {
		t.Errorf("L = %v, want 12", p.LeaveMonths)
	}
	for _, m := range p.Months[:12] {
		eq(t, "f", m.Leave13, 13)
		eq(t, "childcare", m.Childcare, Cents(0))
		eq(t, "lost", m.LostPay, Cents(3_900_00))
	}
	eq(t, "A", p.AfterLeaveMonth, 37)
	eq(t, "len", len(p.Months), 13)
	eq(t, "AfterLeave.Month", p.AfterLeave.Month, 37)
	// Month 37: back at work, full childcare.
	eq(t, "free cash after leave", p.FreeCashAfterLeave, Cents(392_94))
	eq(t, "LostPayTotal (year one only)", p.LostPayTotal, Cents(12*3_900_00))
}

// AC8.18 (engine part): clamping.
func TestBabyClamp(t *testing.T) {
	in := DefaultBabyInput()
	in.ArrivalMonths = 200
	in.LeaveWeeks = -3
	in.LeavePayPct = math.NaN()
	in.SharePct = 140
	in.Childcare = -1
	in.OtherCosts = MaxCents
	in.Insurance = MaxCents
	in.OneTime = MaxCents
	in.Saved = -5
	in.AGI = MaxCents
	in.Filing = "x"
	adj := in.Clamp()
	for _, f := range []string{"bby", "lvw", "lvp", "shr", "chc", "bco", "bhp", "bot", "bfs", "agi", "fs"} {
		if !hasAdj(adj, f) {
			t.Errorf("no adjustment for %s: %v", f, adj)
		}
	}
	eq(t, "bby", in.ArrivalMonths, 120)
	eq(t, "lvw", in.LeaveWeeks, 0)
	eq(t, "lvp", in.LeavePayPct, 0.0)
	eq(t, "shr", in.SharePct, 100.0)
	eq(t, "fs", in.Filing, FilingSingle)
	eq(t, "bot", in.OneTime, MaxBabyOneTime)
}

func TestBabyLeaveFraction13(t *testing.T) {
	tests := []struct{ weeks, k, want int }{
		{12, 1, 13}, {12, 2, 13}, {12, 3, 10}, {12, 4, 0},
		{0, 1, 0},
		{4, 1, 12}, {4, 2, 0}, // 4 weeks = 12/13 month
		{13, 3, 13}, {13, 4, 0}, // 13 weeks = exactly 3 months
		{52, 12, 13}, {52, 13, 0},
		{60, 13, 0}, {-1, 1, 0}, // clamped weeks
	}
	for _, tc := range tests {
		if got := LeaveFraction13(tc.weeks, tc.k); got != tc.want {
			t.Errorf("f(%d weeks, k=%d) = %d, want %d", tc.weeks, tc.k, got, tc.want)
		}
	}
}

// Edge cases from PRD §5.8 and general invariants.
func TestBabyEdgeCases(t *testing.T) {
	tests := []struct {
		name  string
		mod   func(*BabyInput)
		check func(*testing.T, BabyResult)
	}{
		{"negative free cash today (AC1.3)", func(in *BabyInput) { in.TakeHome = 2_500_00 }, func(t *testing.T, r BabyResult) {
			eq(t, "overspent", r.Overspent, true)
			eq(t, "FCF1", r.FreeCashToday, Cents(-295_98))
			if r.Plan.Target <= 0 {
				t.Errorf("target still computed, got %v", r.Plan.Target)
			}
		}},
		{"no debts", func(in *BabyInput) { in.Debts = nil }, func(t *testing.T, r BabyResult) {
			eq(t, "debtPay today", r.DebtPayToday, Cents(0))
			for _, m := range r.Plan.Months {
				eq(t, "debtPay", m.DebtPay, Cents(0))
				eq(t, "FCF", m.FreeCash, Cents(1_600_00))
			}
			eq(t, "freed", r.TimingNote.FreedMonthly, Cents(0))
		}},
		{"share 0", func(in *BabyInput) { in.SharePct = 0 }, func(t *testing.T, r BabyResult) {
			eq(t, "tax help", r.Tax.Monthly, Cents(0))
			eq(t, "one-time", r.Plan.OneTimeShare, Cents(0))
			for _, m := range r.Plan.Months {
				eq(t, "baby", m.BabyCosts, Cents(0))
			}
			// Only lost pay and own essentials: 2 × (1,254.02 − 3,900) + (1,254.02 − 3,000).
			eq(t, "target", r.Plan.Target, Cents(2*2_645_98+1_745_98))
		}},
		{"AGI 0", func(in *BabyInput) { in.AGI = 0 }, func(t *testing.T, r BabyResult) {
			eq(t, "rate", r.Tax.RatePct, 50)
			eq(t, "CDCC", r.Tax.CDCC, Cents(1_500_00))
		}},
		{"high AGI single", func(in *BabyInput) { in.AGI = 1_000_000_00 }, func(t *testing.T, r BabyResult) {
			eq(t, "CTC", r.Tax.CTC, Cents(0))
			eq(t, "rate", r.Tax.RatePct, 20)
			eq(t, "CDCC", r.Tax.CDCC, Cents(600_00))
		}},
		{"high AGI joint", func(in *BabyInput) { in.AGI, in.Filing = 420_000_00, FilingJoint }, func(t *testing.T, r BabyResult) {
			eq(t, "CTC", r.Tax.CTC, Cents(1_200_00))
		}},
		{"debt paid inside year one uses its final payment", func(in *BabyInput) { in.ArrivalMonths = 12 }, func(t *testing.T, r BabyResult) {
			// Car loan's final payment falls in month 22 (k = 10).
			m := r.Plan.Months[9]
			eq(t, "month", m.Month, 22)
			if m.DebtPay <= 345_98 || m.DebtPay >= 495_98 {
				t.Errorf("month 22 debtPay = %v, want between $345.98 and $495.98", m.DebtPay)
			}
			eq(t, "month 23", r.Plan.Months[10].DebtPay, Cents(345_98))
		}},
		{"max arrival", func(in *BabyInput) { in.ArrivalMonths = 120; in.LeaveWeeks = 52 }, func(t *testing.T, r BabyResult) {
			eq(t, "A", r.Plan.AfterLeaveMonth, 133)
			eq(t, "len timeline", len(r.Timeline.WithFund), 133)
		}},
		{"partial leave pay", func(in *BabyInput) { in.LeavePayPct = 60 }, func(t *testing.T, r BabyResult) {
			eq(t, "lost1", r.Plan.Months[0].LostPay, Cents(1_560_00))
			eq(t, "lost3", r.Plan.Months[2].LostPay, Cents(1_200_00))
		}},
		{"payment below interest (debt never pays off)", func(in *BabyInput) {
			in.Debts = []Debt{{Type: DebtCard, Balance: 4_000_00, APR: 22.83, MinPayment: 50_00}}
		}, func(t *testing.T, r BabyResult) {
			for _, m := range r.Plan.Months {
				eq(t, "debtPay", m.DebtPay, Cents(50_00))
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { tc.check(t, babyWith(tc.mod)) })
	}
}

// Invariants over a grid of extreme inputs: no panic, waterfall identity,
// targets never negative, saving covers the need, timeline consistency.
func TestBabyInvariants(t *testing.T) {
	ths := []Cents{0, 1_00, 3_900_00, MaxTakeHome}
	costs := []Cents{0, 1_250_00, MaxBabyChildcare}
	ns := []int{0, 1, 24, 120}
	weeks := []int{0, 1, 12, 13, 51, 52}
	pays := []float64{0, 33.33, 100}
	shares := []float64{0, 50, 100}
	for _, th := range ths {
		for _, chc := range costs {
			for _, n := range ns {
				for _, w := range weeks {
					for _, lp := range pays {
						for _, s := range shares {
							in := DefaultBabyInput()
							in.TakeHome, in.Childcare, in.ArrivalMonths, in.LeaveWeeks, in.LeavePayPct, in.SharePct = th, chc, n, w, lp, s
							in.OtherCosts, in.Insurance, in.OneTime = MaxBabyOtherCosts, MaxBabyInsurance, MaxBabyOneTime
							in.Saved = 5_000_00
							r := PlanBaby(in)
							p := r.Plan
							if p.Target < 0 || p.Need < 0 || p.SavePerMonth < 0 || p.LostPayTotal < 0 {
								t.Fatalf("negative output: %+v", p)
							}
							if got := p.OneTimeShare + p.LostToLow + p.BabyToLow - p.FreeCashToLow - p.TaxHelpToLow; got != p.Target && p.Target > 0 {
								t.Fatalf("waterfall %v != target %v (in %+v)", got, p.Target, in)
							}
							if n >= 1 && p.SavePerMonth*Cents(n) < p.Need {
								t.Fatalf("saving %v × %d < need %v", p.SavePerMonth, n, p.Need)
							}
							if n >= 1 && p.Need > 0 && (p.SavePerMonth-1)*Cents(n) >= p.Need {
								t.Fatalf("saving %v is not the ceiling", p.SavePerMonth)
							}
							for _, v := range r.Timeline.WithFund[n:] {
								if n == 0 {
									v += p.Need // "needed now" on top of what's saved
								}
								if v < 0 {
									t.Fatalf("fund line dips below $0: %v (in %+v)", v, in)
								}
							}
							if p.AfterLeave.Month != p.AfterLeaveMonth {
								t.Fatalf("after-leave month mismatch")
							}
							for _, m := range p.Months {
								if m.LostPay < 0 || m.LostPay > in.TakeHome || m.Childcare < 0 || m.BabyCosts < 0 {
									t.Fatalf("bad month %+v", m)
								}
							}
							finite(t, "L", p.LeaveMonths)
						}
					}
				}
			}
		}
	}
}

func TestBabyHugeAndHostileInputs(t *testing.T) {
	in := BabyInput{
		TakeHome: MaxCents, Rent: -MaxCents, OtherEssentials: MaxCents, AGI: -1,
		ArrivalMonths: -10, LeaveWeeks: 1 << 30, LeavePayPct: math.Inf(1), SharePct: math.Inf(-1),
		Childcare: MaxCents, OtherCosts: MaxCents, Insurance: MaxCents, OneTime: MaxCents, Saved: MaxCents,
		Filing: "<script>", Debts: make([]Debt, 20),
	}
	r := PlanBaby(in)
	eq(t, "N", r.Plan.ArrivalMonths, 0)
	eq(t, "weeks", r.Input.LeaveWeeks, 52)
	eq(t, "shr reset to default", r.Input.SharePct, DefaultBabySharePct)
	eq(t, "filing", r.Input.Filing, FilingSingle)
	if len(r.Input.Debts) != MaxDebts {
		t.Errorf("debts = %d", len(r.Input.Debts))
	}
	if r.Plan.Target < 0 {
		t.Errorf("target %v", r.Plan.Target)
	}
	// Zero-value input: everything 0, nothing needed.
	z := PlanBaby(BabyInput{})
	eq(t, "zero target", z.Plan.Target, Cents(0))
	eq(t, "zero covered", z.Plan.Covered, true)
	eq(t, "zero FCF", z.FreeCashToday, Cents(0))
}

func TestBabyRulesTable(t *testing.T) {
	r := Baby2026
	eq(t, "CTC", r.CTC, Cents(2_200_00))
	eq(t, "ACTC", r.ACTCMax, Cents(1_700_00))
	eq(t, "CDCC limit", r.CDCCExpenseLimit1, Cents(3_000_00))
	eq(t, "DCFSA", r.DCFSALimit, Cents(7_500_00))
	eq(t, "marginal bp", r.MarginalTaxBP, int64(2200))
	eq(t, "FICA bp", r.FICABP, int64(math.Round(FICARatePct*100)))
	eq(t, "verified", r.LastVerified, "2026-12-20")
}

// Ruling P-2: the chart 4 debt sentence compares the 12- and 36-month runs.
func TestBabyTimingNoteP2(t *testing.T) {
	tests := []struct {
		name     string
		mod      func(*BabyInput)
		a12, a36 int
		freed    Cents
		debts    []int
		show     bool
		covered  bool
	}{
		{"AC8.9 defaults: car loan", nil, 16, 40, 150_00, []int{2}, true, false},
		{"AC8.17 year of leave: car already gone", func(in *BabyInput) { in.LeaveWeeks = 52 }, 25, 49, 0, nil, false, false},
		{"no debts", func(in *BabyInput) { in.Debts = nil }, 16, 40, 0, nil, false, false},
		{"two debts paid off in between", func(in *BabyInput) {
			in.Debts = []Debt{
				{Type: DebtAuto, Label: "Car loan", Balance: 3_000_00, APR: 7, MinPayment: 150_00},    // month 22
				{Type: DebtCard, Label: "Credit card", Balance: 2_000_00, APR: 0, MinPayment: 100_00}, // month 20
				{Type: DebtStudent, Label: "Student loan", Balance: 20_000_00, APR: 6.39, MinPayment: 225_98},
			}
		}, 16, 40, 250_00, []int{0, 1}, true, false},
		{"covered in both runs", func(in *BabyInput) { in.Saved = 20_000_00 }, 16, 40, 150_00, []int{2}, true, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := babyWith(tc.mod)
			n := r.TimingNote
			eq(t, "A12", r.Timing[n.From].AfterLeaveMonth, tc.a12)
			eq(t, "A36", r.Timing[n.To].AfterLeaveMonth, tc.a36)
			eq(t, "D", n.FreedMonthly, tc.freed)
			if fmtInts(n.FreedDebts) != fmtInts(tc.debts) {
				t.Errorf("P = %v, want %v", n.FreedDebts, tc.debts)
			}
			eq(t, "show", n.ShowFreed(), tc.show)
			eq(t, "covered", n.Covered, tc.covered)
		})
	}
}

func fmtInts(v []int) string {
	s := ""
	for _, i := range v {
		s += itoa(i) + ","
	}
	return s
}

// AC8.21 (engine part): overspent, arriving now.
func TestBabyAC8_21_ShortfallWaterfall(t *testing.T) {
	p := babyWith(func(in *BabyInput) { in.TakeHome, in.ArrivalMonths = 2_500_00, 0 }).Plan
	eq(t, "k*", p.LowK, 12)
	eq(t, "target", p.Target, Cents(21_352_03))
	eq(t, "one-time", p.OneTimeShare, Cents(2_275_00))
	eq(t, "lost", p.LostToLow, Cents(6_923_08))
	eq(t, "baby", p.BabyToLow, Cents(10_227_23))
	eq(t, "free cash (negative)", p.FreeCashToLow, Cents(-3_551_76))
	eq(t, "tax help", p.TaxHelpToLow, Cents(1_625_04))
}

// AC8.22 (engine part): target 0 vs. already saved.
func TestBabyAC8_22_CoveredVsSaved(t *testing.T) {
	z := babyWith(func(in *BabyInput) { in.LeavePayPct, in.OneTime = 100, 0 }).Plan
	eq(t, "target", z.Target, Cents(0))
	eq(t, "covered", z.Covered, true)
	s := babyWith(func(in *BabyInput) { in.Saved = 12_000_00 }).Plan
	eq(t, "target", s.Target, Cents(10_165_41))
	eq(t, "covered", s.Covered, true)
}
