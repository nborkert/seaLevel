package web

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/nborkert/seaLevel/internal/finance"
)

// This file turns engine results into the data behind the animated seascape
// (static/scene.js). One rule holds in every scene: the water's surface is
// $0. Nothing is calculated here; every value is an engine value, sampled at
// whole months, so the scene, the sentences and the tables always agree.

// Scene is one seascape. It travels in the page as a data attribute.
type Scene struct {
	// Kind picks the landscape: "falls", "range", "mirage", "currents",
	// "swell" or "light".
	Kind string `json:"kind"`
	// Axis is "step", "month" or "age".
	Axis  string `json:"axis"`
	Year  int    `json:"year,omitempty"`  // calendar year of month 0
	Month int    `json:"month,omitempty"` // calendar month (1–12) of month 0
	Age   int    `json:"age,omitempty"`   // age at month 0
	// At holds the sampled months; every series has one value for each.
	At     []int         `json:"at"`
	Series []SceneSeries `json:"series"`
	Marks  []SceneMark   `json:"marks,omitempty"`
	Steps  []SceneStep   `json:"steps,omitempty"`
	// Focus is the month the boat sails to.
	Focus int    `json:"focus"`
	Unit  string `json:"unit,omitempty"`
}

// SceneSeries is one shape in the scene, in dollars.
type SceneSeries struct {
	Name string `json:"name"`
	// Role: "land" (stacked when Stack), "ghost", "line", "level" or
	// "read" (shown only in the readout).
	Role  string    `json:"role"`
	Stack bool      `json:"stack,omitempty"`
	Color int       `json:"color"` // chart palette slot, same as the figures
	V     []float64 `json:"v"`
}

// SceneMark pins a label to a month. Kind "sun", "moon" and "tower" also
// place that object in the landscape.
type SceneMark struct {
	X     int      `json:"x"`
	Y     *float64 `json:"y,omitempty"`
	Kind  string   `json:"kind"`
	Label string   `json:"label"`
	Sub   string   `json:"sub,omitempty"`
}

// SceneStep is one terrace of the paycheck falls.
type SceneStep struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`        // what this step takes (0 for take-home)
	Left   float64 `json:"left"`          // what is left after it
	Sea    bool    `json:"sea,omitempty"` // the last step: what reaches the sea
	Color  int     `json:"color"`
}

// JSON encodes the scene for the data-scene attribute (html/template
// escapes it for the attribute context).
func (s *Scene) JSON() (string, error) {
	if s == nil {
		return "", nil
	}
	b, err := json.Marshal(s)
	return string(b), err
}

// sceneMonths samples 0…n at up to about 240 steps and always includes n and
// every month in must, so key dates are shown exactly.
func sceneMonths(n int, must ...int) []int {
	step := (n + 239) / 240
	if step < 1 {
		step = 1
	}
	need := map[int]bool{n: true}
	for _, m := range must {
		if m >= 0 && m <= n {
			need[m] = true
		}
	}
	var at []int
	for m := 0; m <= n; m++ {
		if m%step == 0 || need[m] {
			at = append(at, m)
		}
	}
	return at
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// sample reads a monthly series at the given months. Past its end a series
// holds its last value (a paid-off debt stays at $0).
func sample(at []int, vals []finance.Cents, real bool, inflation float64) []float64 {
	out := make([]float64, len(at))
	for i, m := range at {
		if len(vals) > 0 {
			out[i] = round2(money(vals[min(m, len(vals)-1)], real, inflation, m))
		}
	}
	return out
}

func (s *Server) monthScene(kind string, at []int) *Scene {
	y, m := startOfMonth(s.now())
	return &Scene{Kind: kind, Axis: "month", Year: y, Month: m, At: at}
}

func at(v float64) *float64 { return &v }

// snapshotScene: the paycheck as a waterfall. Each drop is a bill; what is
// left at the last ledge pours into the sea.
func snapshotScene(r finance.SnapshotResult) *Scene {
	sc := &Scene{Kind: "falls", Axis: "step"}
	left := r.Input.TakeHome
	sc.Steps = append(sc.Steps, SceneStep{Label: "Take-home pay", Left: dollars(left), Color: 3})
	color := map[string]int{"rent": 1, "essentials": 4, "debt": 2}
	for _, sl := range r.Paycheck {
		if sl.Kind == "free" || sl.Amount == 0 {
			continue
		}
		left -= sl.Amount
		sc.Steps = append(sc.Steps, SceneStep{Label: strings.TrimSuffix(sl.Label, " minimum"), Amount: dollars(sl.Amount), Left: dollars(left), Color: color[sl.Kind]})
	}
	sc.Steps = append(sc.Steps, SceneStep{Label: "Free cash", Left: dollars(r.FreeCashFlow), Color: 3, Sea: true})
	for i := range sc.Steps {
		sc.At = append(sc.At, i)
	}
	sc.Focus = len(sc.Steps) - 1
	return sc
}

// debtsScene: each debt is a mountain ridge, stacked, wearing down to the
// sea. The sun stands over the debt-free date.
func debtsScene(s *Server, r finance.PayoffResult) *Scene {
	plan, base := r.Plan, r.Baseline
	end := base.DebtFreeMonth
	if !base.DebtFree { // minimums never finish: show the plan with room after it
		end = finance.MaxMonths
		if plan.DebtFree {
			end = min(finance.MaxMonths, plan.DebtFreeMonth*5/2)
		}
	}
	end = max(end, plan.DebtFreeMonth, 12)
	must := []int{plan.DebtFreeMonth, base.DebtFreeMonth}
	for _, o := range plan.Debts {
		must = append(must, o.PayoffMonth)
	}
	months := sceneMonths(end, must...)
	sc := s.monthScene("range", months)
	sc.Focus = end
	// Front ridge = the debt that lasts longest, so nothing floats.
	order := make([]int, 0, len(r.Input.Debts))
	for i := range r.Input.Debts {
		if i < len(plan.Debts) && !plan.Debts[i].PaidOff {
			order = append(order, i)
		}
	}
	for k := len(plan.PayoffOrder) - 1; k >= 0; k-- {
		order = append(order, plan.PayoffOrder[k])
	}
	for _, i := range order {
		if r.Input.Debts[i].Balance == 0 {
			continue
		}
		sc.Series = append(sc.Series, SceneSeries{Name: r.Input.Debts[i].Label, Role: "land", Stack: true, Color: i%6 + 1, V: sample(months, plan.Balances[i], false, 0)})
	}
	if len(sc.Series) == 0 {
		return sc
	}
	sc.Series = append(sc.Series,
		SceneSeries{Name: "Minimums only", Role: "ghost", Color: 7, V: sample(months, base.TotalBalance, false, 0)},
		SceneSeries{Name: "You owe", Role: "read", Color: 0, V: sample(months, plan.TotalBalance, false, 0)})
	if plan.DebtFree {
		sc.Focus = plan.DebtFreeMonth
		sc.Marks = append(sc.Marks, SceneMark{X: plan.DebtFreeMonth, Kind: "sun", Label: "Debt-free " + s.dateAt(plan.DebtFreeMonth), Sub: "in " + fmtDuration(plan.DebtFreeMonth)})
	}
	if base.DebtFree && base.DebtFreeMonth > plan.DebtFreeMonth {
		sc.Marks = append(sc.Marks, SceneMark{X: base.DebtFreeMonth, Kind: "shore", Label: "Minimums only: " + s.dateAt(base.DebtFreeMonth)})
	}
	return sc
}

// matchScene: the island your captured match grows into, and above it the
// mirage of the match you leave behind. The full match is the engine's own
// "missed" series at a 0% contribution; captured = full − missed.
func matchScene(s *Server, in *Inputs, r finance.MatchResult) *Scene {
	none := r.Input
	none.ContributionPct = 0
	full := finance.MatchCheck(none).MissedGrowth.Balance
	miss := r.MissedGrowth.Balance
	got := make([]finance.Cents, len(full))
	for i := range full {
		got[i] = full[i] - miss[i]
	}
	n := r.Input.Years * 12
	months := sceneMonths(n)
	sc := s.monthScene("mirage", months)
	sc.Focus, sc.Unit = n, dollarsSuffix(in.Real)
	if r.Now.Available == 0 {
		return sc
	}
	sc.Series = []SceneSeries{
		{Name: "Match you get, invested", Role: "land", Stack: true, Color: 3, V: sample(months, got, in.Real, in.Inflation)},
		{Name: "Match you leave behind", Role: "ghost", Stack: true, Color: 2, V: sample(months, miss, in.Real, in.Inflation)},
	}
	return sc
}

// investScene: two currents rising from below the surface. Under water means
// you owe more than you own.
func investScene(s *Server, in *Inputs, r finance.PayVsInvestResult) *Scene {
	surface := func(p finance.Path) int { // first month back above water, 0 if n/a
		if len(p.NetWorth) == 0 || p.NetWorth[0] >= 0 {
			return 0
		}
		for m, v := range p.NetWorth {
			if v >= 0 {
				return m
			}
		}
		return 0
	}
	a, b := surface(r.Prepay), surface(r.Invest)
	months := sceneMonths(r.Input.Months, a, b, r.Prepay.DebtFreeMonth)
	sc := s.monthScene("currents", months)
	sc.Focus, sc.Unit = r.Input.Months, dollarsSuffix(in.Real)
	sc.Series = []SceneSeries{
		{Name: "Prepay the debt", Role: "line", Color: 1, V: sample(months, r.Prepay.NetWorth, in.Real, in.Inflation)},
		{Name: "Invest the extra", Role: "line", Color: 2, V: sample(months, r.Invest.NetWorth, in.Real, in.Inflation)},
	}
	if a > 0 {
		sc.Marks = append(sc.Marks, SceneMark{X: a, Y: at(0), Kind: "dot", Label: "Above water " + s.dateAt(a), Sub: "own more than you owe"})
	}
	return sc
}

// waitingScene: two swells. The one that starts now has longer to build.
func waitingScene(in *Inputs, r finance.WaitResult) *Scene {
	d := r.Input.DelayYears * 12
	months := sceneMonths(r.Months, d)
	put := make([]float64, len(months)) // deposits so far, in the same dollars
	c := r.Now.Contributions
	total, prev := c[0].Dollars(), 0
	for i, m := range months {
		for k := prev + 1; k <= m; k++ {
			total += money(c[k]-c[k-1], in.Real, in.Inflation, k)
		}
		prev, put[i] = m, round2(total)
	}
	sc := &Scene{Kind: "swell", Axis: "age", Age: r.Input.CurrentAge, At: months, Focus: r.Months, Unit: dollarsSuffix(in.Real)}
	wait := "Wait " + plural(r.Input.DelayYears, "year", "years")
	if d > 0 {
		sc.Series = append(sc.Series, SceneSeries{Name: wait, Role: "land", Color: 2, V: sample(months, r.Later.Balance, in.Real, in.Inflation)})
	}
	sc.Series = append(sc.Series,
		SceneSeries{Name: "Start now", Role: "land", Color: 1, V: sample(months, r.Now.Balance, in.Real, in.Inflation)},
		SceneSeries{Name: "You put in (start now)", Role: "read", Color: 4, V: put})
	return sc
}

// emergencyScene: a headland building up in a storm, to a lighthouse at the
// target.
func emergencyScene(s *Server, r finance.EmergencyResult) *Scene {
	n := len(r.Balance) - 1
	months := sceneMonths(n, r.Goal.Months)
	sc := s.monthScene("light", months)
	sc.Focus = n
	if r.Input.Essentials == 0 {
		return sc
	}
	flat := func(c finance.Cents) []float64 {
		v := make([]float64, len(months))
		for i := range v {
			v[i] = dollars(c)
		}
		return v
	}
	sc.Series = []SceneSeries{
		{Name: "Your savings", Role: "land", Color: 3, V: sample(months, r.Balance, false, 0)},
		{Name: "Target", Role: "level", Color: 1, V: flat(r.Target)},
	}
	for _, g := range r.Guides {
		if g.Amount < r.Target {
			sc.Series = append(sc.Series, SceneSeries{Name: plural(g.Months, "month", "months") + " of essentials", Role: "level", Color: 4, V: flat(g.Amount)})
		}
	}
	if r.Goal.Reached {
		sc.Focus = r.Goal.Months
		sub := "in " + fmtDuration(r.Goal.Months)
		label := "Target reached " + s.dateAt(r.Goal.Months)
		if r.AlreadyReached {
			label, sub = "Target already reached", ""
		}
		sc.Marks = append(sc.Marks, SceneMark{X: r.Goal.Months, Y: at(dollars(r.Balance[r.Goal.Months])), Kind: "tower", Label: label, Sub: sub})
	}
	return sc
}

// loansScene: two ranges at dusk, one for each plan's balance.
func loansScene(s *Server, r finance.LoanPlanResult) *Scene {
	std, rap := r.Standard, r.RAP
	end := max(len(std.Balance), len(rap.Balance), 13) - 1
	months := sceneMonths(end, std.PayoffMonth, rap.PayoffMonth)
	sc := s.monthScene("range", months)
	a := SceneSeries{Name: "Standard 10-year", Role: "land", Color: 1, V: sample(months, std.Balance, false, 0)}
	b := SceneSeries{Name: "RAP", Role: "land", Color: 3, V: sample(months, rap.Balance, false, 0)}
	sum := func(v []float64) (t float64) {
		for _, x := range v {
			t += x
		}
		return t
	}
	sc.Series = []SceneSeries{a, b} // the lower range stands in front
	if sum(b.V) < sum(a.V) {
		sc.Series = []SceneSeries{b, a}
	}
	sc.Focus = end
	if std.PaidOff && std.PayoffMonth > 0 {
		sc.Marks = append(sc.Marks, SceneMark{X: std.PayoffMonth, Kind: "shore", Label: "Standard paid off " + s.dateAt(std.PayoffMonth)})
	}
	if rap.PaidOff && rap.PayoffMonth > 0 {
		sc.Focus = rap.PayoffMonth
		sc.Marks = append(sc.Marks, SceneMark{X: rap.PayoffMonth, Kind: "sun", Label: "RAP paid off " + s.dateAt(rap.PayoffMonth)})
	}
	return sc
}

// babyScene: a night passage. The moon rises over the arrival; below the
// surface you are borrowing to get by.
func babyScene(s *Server, r finance.BabyResult) *Scene {
	p, tl := r.Plan, r.Timeline
	n := p.ArrivalMonths
	months := sceneMonths(len(tl.WithFund)-1, n, tl.LowNoFundMonth)
	sc := s.monthScene("currents", months)
	with := "Saving " + mc(p.SavePerMonth) + " a month"
	if n == 0 {
		with = "No time to save"
	}
	sc.Series = []SceneSeries{
		{Name: with, Role: "line", Color: 4, V: sample(months, tl.WithFund, false, 0)},
		{Name: "With no baby fund", Role: "line", Color: 1, V: sample(months, tl.NoFund, false, 0)},
	}
	sc.Focus = n
	sc.Marks = append(sc.Marks, SceneMark{X: n, Kind: "moon", Label: "Baby arrives " + s.dateAt(n)})
	if tl.LowNoFund < 0 {
		sc.Focus = tl.LowNoFundMonth
		sc.Marks = append(sc.Marks, SceneMark{X: tl.LowNoFundMonth, Y: at(dollars(tl.LowNoFund)), Kind: "dot", Label: mw(-tl.LowNoFund) + " short", Sub: s.dateAt(tl.LowNoFundMonth)})
	}
	return sc
}
