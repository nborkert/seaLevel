package web

import (
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nborkert/seaLevel/internal/finance"
)

// Limits shared by parsing and rendering.
const (
	MaxDebts       = finance.MaxDebts      // PRD §5.1 / §6.4
	MaxQueryBytes  = 2048                  // PRD §6.4: URL limited to 2 KB
	maxValueLen    = 32                    // longest accepted numeric value
	maxLabelRunes  = finance.MaxLabelRunes // longest accepted debt label
	defaultExtra   = 200.0
	defaultMExtra4 = 200.0
)

// Debt types (short codes used in the URL).
var debtTypes = []option{
	{"sl", "Student loan"},
	{"cc", "Credit card"},
	{"auto", "Car loan"},
	{"pl", "Personal loan"},
	{"oth", "Other"},
}

func debtTypeName(code string) string {
	for _, o := range debtTypes {
		if o.Value == code {
			return o.Label
		}
	}
	return "Other"
}

// Debt is one row of the user's debts.
type Debt struct {
	Type    string  // sl, cc, auto, pl, oth
	Label   string  // user label (plain text; escaped on output)
	Balance float64 // dollars
	APR     float64 // percent, e.g. 6.39
	Min     float64 // minimum monthly payment, dollars
	// NeverPaysOff is set when Min is at or below the first month's interest.
	NeverPaysOff bool
}

// Name returns the display label, falling back to the type name.
func (d Debt) Name() string {
	if d.Label != "" {
		return d.Label
	}
	return debtTypeName(d.Type)
}

// FirstMonthInterest is round(balance × APR/12, 2) (PRD §5.0).
func (d Debt) FirstMonthInterest() float64 {
	return roundCents(d.Balance * d.APR / 100 / 12)
}

// Inputs is the full, validated scenario: the shared snapshot plus every
// module's own inputs. It is reconstructed from the URL on every request.
type Inputs struct {
	// M1 snapshot.
	Salary, TakeHome, Rent, Essentials, Cash, Invested float64
	Contrib, MatchRate, MatchCap                       float64 // percents
	Debts                                              []Debt

	// Global assumptions.
	Return, Inflation float64 // percents
	Real              bool    // show in today's dollars

	// M2 debt payoff.
	Extra     float64
	Snowball  bool
	Lump      float64
	LumpMonth float64

	// M3 match.
	Years, SalaryGrowth float64

	// M4 pay vs invest. Target 0 means the module's own default loan;
	// 1..8 means the snapshot debt with that number.
	Target       int
	Extra4       float64
	HorizonMonth float64

	// M5 cost of waiting.
	MonthlyInvest, Age, TargetAge, Delay float64

	// M6 emergency fund.
	EFMonths, MonthlySave, APY float64

	// M7 student loans.
	AGI           float64 // defaults to Salary when not set
	Dependents    float64
	IncomeGrowth  float64
	WaiveInterest bool // model the RAP unpaid-interest waiver (off by default)

	// M8 planning for a baby.
	BabyMonths, Childcare, BabyOther, BabyInsurance, BabyOneTime float64
	LeaveWeeks, LeavePay, CostShare, BabySaved                   float64
	DCFSA                                                        bool // employer offers a Dependent Care FSA
	Joint                                                        bool // tax filing status: married filing jointly

	set         map[string]bool // keys explicitly provided (and valid) in the request
	debtsSet    bool
	Adjustments []Adjustment
	// Notes are informational field notes that are not adjustments (the
	// input was kept as entered), e.g. the IRS 401(k) limit warning.
	Notes map[string]string
}

// NoteFor returns the informational note for a field key, if any.
func (in *Inputs) NoteFor(key string) string { return in.Notes[key] }

// ParseQuery parses a raw query string. Malformed pairs (bad %-escapes,
// for example) are skipped, and the user is told part of the link was
// unreadable.
func ParseQuery(raw string) (*Inputs, bool) {
	q, err := url.ParseQuery(raw)
	in, adjusted := ParseInputs(q)
	if err != nil {
		in.adjust("link", "Part of this link couldn't be read, so those values use their defaults.")
		adjusted = true
	}
	return in, adjusted
}

// Adjustment is a user-visible note that an input was changed or ignored.
type Adjustment struct {
	Key     string // form field key (for aria-describedby)
	Message string
}

// IsSet reports whether key was provided explicitly.
func (in *Inputs) IsSet(key string) bool { return in.set[key] }

// MessageFor returns the adjustment message for a field key, if any.
func (in *Inputs) MessageFor(key string) string {
	for _, a := range in.Adjustments {
		if a.Key == key {
			return a.Message
		}
	}
	return ""
}

func (in *Inputs) adjust(key, format string, args ...any) {
	in.Adjustments = append(in.Adjustments, Adjustment{Key: key, Message: fmt.Sprintf(format, args...)})
}

// unit says how a numeric field is displayed and how much precision it keeps.
type unit int

const (
	unitMoney   unit = iota // dollars, kept to cents
	unitPercent             // percent, kept to 2 decimals
	unitInt                 // whole number (years, months, age, count)
)

// numField describes one numeric query parameter.
type numField struct {
	Key, Label, Help string
	Unit             unit
	Min, Max, Def    float64
	Step             string
	// Slider: render as a range input (with SliderMax as the practical
	// top end; larger values fall back to a text input).
	Slider    bool
	SliderMax float64
	Glossary  string
	Per       string // spoken unit suffix for aria-valuetext, e.g. " a month"
	ptr       func(*Inputs) *float64
}

// numFields lists every numeric parameter, in canonical URL order.
var numFields = []numField{
	// Snapshot.
	{Key: "sal", Label: "Gross yearly salary", Help: "Before taxes. Used for your 401(k) match and loan estimate.", Unit: unitMoney, Max: finance.MaxSalary.Dollars(), Def: 60000, ptr: func(i *Inputs) *float64 { return &i.Salary }},
	{Key: "th", Label: "Monthly take-home pay", Help: "What actually lands in your account each month. Find it on your pay stub; we assume your 401(k) is already taken out.", Unit: unitMoney, Max: finance.MaxTakeHome.Dollars(), Def: 3900, Step: "50", Slider: true, SliderMax: 10000, Per: " a month", ptr: func(i *Inputs) *float64 { return &i.TakeHome }},
	{Key: "rent", Label: "Rent + utilities", Help: "Per month.", Unit: unitMoney, Max: finance.MaxMonthlyExpense.Dollars(), Def: 1400, Step: "25", Slider: true, SliderMax: 5000, Per: " a month", ptr: func(i *Inputs) *float64 { return &i.Rent }},
	{Key: "ess", Label: "Other essentials", Help: "Food, transport, insurance, phone. Per month.", Unit: unitMoney, Max: finance.MaxMonthlyExpense.Dollars(), Def: 900, Step: "25", Slider: true, SliderMax: 4000, Per: " a month", ptr: func(i *Inputs) *float64 { return &i.Essentials }},
	{Key: "cash", Label: "Cash savings", Help: "Checking + savings you could use in an emergency.", Unit: unitMoney, Max: finance.MaxBalance.Dollars(), Def: 1000, ptr: func(i *Inputs) *float64 { return &i.Cash }},
	{Key: "inv", Label: "Already invested", Help: "401(k), IRA and brokerage combined.", Unit: unitMoney, Max: finance.MaxBalance.Dollars(), Def: 0, ptr: func(i *Inputs) *float64 { return &i.Invested }},
	{Key: "k", Label: "Your 401(k) contribution", Help: "Percent of gross pay.", Unit: unitPercent, Max: finance.MaxContribPct, Def: 2, Step: "0.5", Slider: true, SliderMax: 25, Glossary: "match", ptr: func(i *Inputs) *float64 { return &i.Contrib }},
	{Key: "mr", Label: "Employer match rate", Help: "100% means they add $1 for every $1 you put in.", Unit: unitPercent, Max: finance.MaxMatchRatePct, Def: 100, Step: "5", Slider: true, SliderMax: 200, Glossary: "match", ptr: func(i *Inputs) *float64 { return &i.MatchRate }},
	{Key: "mc", Label: "Match cap", Help: "They match up to this percent of your pay.", Unit: unitPercent, Max: finance.MaxMatchCapPct, Def: 4, Step: "0.5", Slider: true, SliderMax: 25, ptr: func(i *Inputs) *float64 { return &i.MatchCap }},

	// Global assumptions.
	{Key: "ret", Label: "Expected yearly return", Help: "Returns are not guaranteed; markets can lose value.", Unit: unitPercent, Min: finance.MinReturnPct, Max: finance.MaxReturnPct, Def: finance.DefaultReturnPct, Step: "0.5", Slider: true, SliderMax: 15, ptr: func(i *Inputs) *float64 { return &i.Return }},
	{Key: "inf", Label: "Inflation", Help: "Used for the \"today's dollars\" view.", Unit: unitPercent, Min: finance.MinInflationPct, Max: finance.MaxInflationPct, Def: finance.DefaultInflationPct, Step: "0.5", Slider: true, SliderMax: 10, ptr: func(i *Inputs) *float64 { return &i.Inflation }},

	// M2.
	{Key: "x", Label: "Extra per month toward debt", Help: "On top of all your minimums.", Unit: unitMoney, Max: finance.MaxExtraPayment.Dollars(), Def: defaultExtra, Step: "25", Slider: true, SliderMax: 2000, Per: " a month", ptr: func(i *Inputs) *float64 { return &i.Extra }},
	{Key: "lump", Label: "One-time lump sum", Help: "A tax refund or bonus, for example.", Unit: unitMoney, Max: finance.MaxLumpSum.Dollars(), Def: 0, Step: "100", Slider: true, SliderMax: 20000, ptr: func(i *Inputs) *float64 { return &i.Lump }},
	{Key: "lm", Label: "Lump sum in month", Help: "1 = next month.", Unit: unitInt, Min: 1, Max: finance.MaxMonths, Def: 1, ptr: func(i *Inputs) *float64 { return &i.LumpMonth }},

	// M3.
	{Key: "yrs", Label: "Years to grow", Unit: unitInt, Min: finance.MinYears, Max: finance.MaxYears, Def: 40, Step: "1", Slider: true, SliderMax: 50, Per: " years", ptr: func(i *Inputs) *float64 { return &i.Years }},
	{Key: "sg", Label: "Yearly raise", Help: "Salary steps up every 12 months.", Unit: unitPercent, Max: finance.MaxSalaryGrowthPct, Def: 0, Step: "0.5", Slider: true, SliderMax: 10, ptr: func(i *Inputs) *float64 { return &i.SalaryGrowth }},

	// M4.
	{Key: "px", Label: "Extra per month", Help: "The amount you'd either prepay or invest.", Unit: unitMoney, Max: finance.MaxPayVsInvestExtra.Dollars(), Def: defaultMExtra4, Step: "25", Slider: true, SliderMax: 2000, Per: " a month", ptr: func(i *Inputs) *float64 { return &i.Extra4 }},
	{Key: "hz", Label: "Compare over (months)", Unit: unitInt, Min: finance.MinHorizonMonths, Max: finance.MaxMonths, Def: 120, Step: "12", Slider: true, SliderMax: 600, Per: " months", ptr: func(i *Inputs) *float64 { return &i.HorizonMonth }},

	// M5.
	{Key: "mi", Label: "Monthly investment", Unit: unitMoney, Max: finance.MaxMonthlyInvestment.Dollars(), Def: 300, Step: "25", Slider: true, SliderMax: 2000, Per: " a month", ptr: func(i *Inputs) *float64 { return &i.MonthlyInvest }},
	{Key: "age", Label: "Your age now", Unit: unitInt, Min: finance.MinCurrentAge, Max: finance.MaxCurrentAge, Def: 25, Step: "1", Slider: true, SliderMax: 70, Per: " years old", ptr: func(i *Inputs) *float64 { return &i.Age }},
	{Key: "tage", Label: "Age you'll stop", Unit: unitInt, Min: 19, Max: finance.MaxTargetAge, Def: 65, Step: "1", Slider: true, SliderMax: 80, Per: " years old", ptr: func(i *Inputs) *float64 { return &i.TargetAge }},
	{Key: "dly", Label: "Years you wait", Unit: unitInt, Max: finance.MaxDelayYears, Def: 5, Step: "1", Slider: true, SliderMax: 30, Per: " years", ptr: func(i *Inputs) *float64 { return &i.Delay }},

	// M6.
	{Key: "em", Label: "Target (months of essentials)", Unit: unitInt, Min: finance.MinEmergencyMonths, Max: finance.MaxEmergencyMonths, Def: 3, Step: "1", Slider: true, SliderMax: 12, Per: " months", ptr: func(i *Inputs) *float64 { return &i.EFMonths }},
	{Key: "sv", Label: "Saving per month", Unit: unitMoney, Max: finance.MaxMonthlySaving.Dollars(), Def: 250, Step: "25", Slider: true, SliderMax: 2000, Per: " a month", ptr: func(i *Inputs) *float64 { return &i.MonthlySave }},
	{Key: "apy", Label: "Savings APY", Help: "High-yield savings accounts may pay more than a regular account.", Unit: unitPercent, Max: finance.MaxSavingsAPYPct, Def: 0, Step: "0.25", Slider: true, SliderMax: 10, Glossary: "apy", ptr: func(i *Inputs) *float64 { return &i.APY }},

	// M7.
	{Key: "agi", Label: "Approximate AGI", Help: "Adjusted gross income. Leave blank to use your salary.", Unit: unitMoney, Max: finance.MaxAGI.Dollars(), Def: 0, Glossary: "agi", Step: "1000", Slider: true, SliderMax: 200000, Per: " a year", ptr: func(i *Inputs) *float64 { return &i.AGI }},
	{Key: "dep", Label: "Dependents", Help: "RAP lowers your payment for each dependent.", Unit: unitInt, Max: finance.MaxDependents, Def: 0, Step: "1", Slider: true, SliderMax: 10, Per: " dependents", ptr: func(i *Inputs) *float64 { return &i.Dependents }},
	{Key: "ig", Label: "Yearly income growth", Unit: unitPercent, Max: finance.MaxIncomeGrowthPct, Def: finance.DefaultIncomeGrowthPct, Step: "0.5", Slider: true, SliderMax: 10, ptr: func(i *Inputs) *float64 { return &i.IncomeGrowth }},

	// M8 (PRD §5.8). None of these keys is "d" + digits (debtKeyIndex).
	{Key: "bby", Label: "Baby arrives in (months from now)", Help: "0 means this month, with no time to save first.", Unit: unitInt, Max: finance.MaxBabyArrivalMonths, Def: finance.DefaultBabyArrivalMonths, Step: "1", Slider: true, SliderMax: finance.MaxBabyArrivalMonths, Per: " months", ptr: func(i *Inputs) *float64 { return &i.BabyMonths }},
	{Key: "chc", Label: "Childcare", Help: "Per month. Prices vary a lot by area. Use a local quote, or 0 if a parent or relative will provide care.", Unit: unitMoney, Max: finance.MaxBabyChildcare.Dollars(), Def: finance.DefaultBabyChildcare.Dollars(), Step: "25", Slider: true, SliderMax: 3000, Per: " a month", ptr: func(i *Inputs) *float64 { return &i.Childcare }},
	{Key: "bco", Label: "Other baby costs", Help: "Per month: diapers, formula or food, clothing and supplies.", Unit: unitMoney, Max: finance.MaxBabyOtherCosts.Dollars(), Def: finance.DefaultBabyOtherCosts.Dollars(), Step: "25", Slider: true, SliderMax: 1500, Per: " a month", ptr: func(i *Inputs) *float64 { return &i.BabyOther }},
	{Key: "bhp", Label: "Added health insurance", Help: "Per month. Check your plan's premium for adding a child.", Unit: unitMoney, Max: finance.MaxBabyInsurance.Dollars(), Def: finance.DefaultBabyInsurance.Dollars(), ptr: func(i *Inputs) *float64 { return &i.BabyInsurance }},
	{Key: "bot", Label: "One-time costs", Help: "Birth and newborn care out of pocket, plus nursery and gear. Your plan's out-of-pocket maximum is a realistic ceiling for the birth.", Unit: unitMoney, Max: finance.MaxBabyOneTime.Dollars(), Def: finance.DefaultBabyOneTime.Dollars(), ptr: func(i *Inputs) *float64 { return &i.BabyOneTime }},
	{Key: "lvw", Label: "Your weeks of leave", Help: "12 weeks is the FMLA length.", Unit: unitInt, Max: finance.MaxBabyLeaveWeeks, Def: finance.DefaultBabyLeaveWeeks, Step: "1", Slider: true, SliderMax: finance.MaxBabyLeaveWeeks, Per: " weeks", ptr: func(i *Inputs) *float64 { return &i.LeaveWeeks }},
	{Key: "lvp", Label: "Pay during leave", Help: "Percent of your take-home. From your employer, short-term disability or a state program. 0% means unpaid.", Unit: unitPercent, Max: 100, Def: 0, Step: "5", Slider: true, SliderMax: 100, ptr: func(i *Inputs) *float64 { return &i.LeavePay }},
	{Key: "shr", Label: "Your share of baby costs", Help: "50% if you split costs evenly with a partner, 100% if you'd cover them alone. It applies to every baby cost and tax benefit, but not to your own lost pay.", Unit: unitPercent, Max: 100, Def: finance.DefaultBabySharePct, Step: "5", Slider: true, SliderMax: 100, ptr: func(i *Inputs) *float64 { return &i.CostShare }},
	{Key: "bfs", Label: "Already set aside for the baby", Help: "Separate from your emergency fund.", Unit: unitMoney, Max: finance.MaxBabySaved.Dollars(), Def: 0, ptr: func(i *Inputs) *float64 { return &i.BabySaved }},
}

var fieldByKey = func() map[string]*numField {
	m := make(map[string]*numField, len(numFields))
	for i := range numFields {
		m[numFields[i].Key] = &numFields[i]
	}
	return m
}()

// Default debts (PRD §5.1).
func defaultDebts() []Debt {
	return []Debt{
		{Type: "sl", Label: "Student loan", Balance: 20000, APR: 6.39, Min: 225.98},
		{Type: "cc", Label: "Credit card", Balance: 4000, APR: 22.83, Min: 120},
		{Type: "auto", Label: "Car loan", Balance: 3000, APR: 7.00, Min: 150},
	}
}

// DefaultInputs returns the scenario with every default applied.
func DefaultInputs() *Inputs {
	in, _ := ParseInputs(url.Values{})
	return in
}

// ParseInputs validates query parameters into Inputs. It never fails on
// bad input: unknown keys are ignored, unreadable values fall back to the
// default and out-of-range values are clamped; each change is recorded in
// Adjustments. The returned bool reports whether any adjustment was made.
func ParseInputs(q url.Values) (*Inputs, bool) {
	in := &Inputs{set: map[string]bool{}, Notes: map[string]string{}}
	for i := range numFields {
		f := &numFields[i]
		p := f.ptr(in)
		*p = f.Def
		raw := strings.TrimSpace(first(q, f.Key))
		if raw == "" {
			continue
		}
		v, ok := parseNumber(raw)
		if !ok {
			used := f.format(f.Def)
			if f.Key == "agi" { // AGI falls back to the salary (parsed earlier), not to $0
				used = "your salary, " + f.format(in.Salary)
			}
			in.adjust(f.Key, "We couldn't read %q for %s, so we used %s.", clip(raw, 12), lower(f.Label), used)
			continue
		}
		*p = f.clamp(in, v)
		in.set[f.Key] = true
	}

	// Enumerations.
	if s := first(q, "st"); s != "" {
		switch s {
		case "sb":
			in.Snowball = true
			in.set["st"] = true
		case "av":
			in.set["st"] = true
		default:
			in.adjust("st", "Unknown payoff strategy, so we used Avalanche.")
		}
	}
	if s := first(q, "real"); s != "" {
		in.Real = s == "1" || s == "on" || s == "true"
		in.set["real"] = true
	}

	if s := first(q, "wv"); s != "" {
		in.WaiveInterest = s == "1" || s == "on" || s == "true"
		in.set["wv"] = true
	}
	if s := first(q, "dcf"); s != "" {
		in.DCFSA = s == "1" || s == "on" || s == "true"
		in.set["dcf"] = true
	}
	if s := first(q, "fs"); s != "" {
		switch s {
		case "j":
			in.Joint = true
			in.set["fs"] = true
		case "s":
			in.set["fs"] = true
		default:
			in.adjust("fs", "Unknown tax filing status, so we used single or head of household.")
		}
	}

	parseDebts(in, q)

	if s := strings.TrimSpace(first(q, "tgt")); s != "" {
		n, err := strconv.Atoi(s)
		switch {
		case err != nil || n < 0 || n > MaxDebts:
			in.adjust("tgt", "Unknown debt choice, so we used the example $30,000 student loan.")
		case n > len(in.Debts):
			in.adjust("tgt", "That debt no longer exists, so we used the example $30,000 student loan.")
		default:
			in.Target = n
			in.set["tgt"] = true
		}
	}

	// Cross-field rules.
	if in.TargetAge <= in.Age {
		if in.set["tage"] || in.set["age"] {
			in.dropAdjust("tage")
			in.adjust("tage", "The stop age must be after your current age, so we used %d.", int(in.Age)+1)
		}
		in.TargetAge = math.Min(in.Age+1, finance.MaxTargetAge)
	}
	if span := float64(finance.MaxMonths / 12); in.TargetAge-in.Age > span {
		in.dropAdjust("tage")
		in.adjust("tage", "We model up to %d years of investing, so we used a stop age of %d.", int(span), int(in.Age+span))
		in.TargetAge = in.Age + span
	}
	if span := in.TargetAge - in.Age; in.Delay > span {
		in.dropAdjust("dly")
		in.adjust("dly", "You can't wait longer than you invest, so we used %s.", fmtYears(int(span)))
		in.Delay = span
	}
	if !in.set["agi"] {
		in.AGI = in.Salary
	}
	// AC1.3: when essentials and minimums exceed take-home, modules that
	// need extra cash default the extra amount to $0.
	if in.FreeCashFlow() < 0 {
		if !in.set["x"] {
			in.Extra = 0
		}
		if !in.set["px"] {
			in.Extra4 = 0
		}
	}
	if in.Salary*in.Contrib/100 > IRS401kLimit {
		in.Notes["k"] = fmt.Sprintf("At %s of pay you'd contribute %s a year, above the 2026 IRS limit of %s for employee 401(k) deferrals.",
			fmtPct(in.Contrib), fmtMoney(in.Salary*in.Contrib/100), fmtMoney(IRS401kLimit))
	}
	return in, len(in.Adjustments) > 0
}

// IRS401kLimit is the 2026 employee deferral limit (IRS IR-2025-111).
var IRS401kLimit = finance.Limit401k2026.Dollars()

func (f *numField) clamp(in *Inputs, v float64) float64 {
	orig := v
	switch f.Unit {
	case unitMoney:
		v = roundCents(v)
	case unitPercent:
		v = math.Round(v*100) / 100
	case unitInt:
		v = math.Round(v)
	}
	if v < f.Min {
		in.adjust(f.Key, "%s can't be below %s, so we used %s.", f.Label, f.format(f.Min), f.format(f.Min))
		return f.Min
	}
	if v > f.Max {
		in.adjust(f.Key, "%s is capped at %s, so we used %s.", f.Label, f.format(f.Max), f.format(f.Max))
		return f.Max
	}
	if f.Unit == unitInt && v != orig {
		in.adjust(f.Key, "%s uses whole numbers, so we used %s.", f.Label, f.format(v))
	}
	return v
}

func (f *numField) format(v float64) string {
	switch f.Unit {
	case unitMoney:
		if v == math.Trunc(v) {
			return fmtMoney(v)
		}
		return fmtMoneyCents(v)
	case unitPercent:
		return fmtPct(v)
	default:
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
}

// dropAdjust removes earlier messages for key (when a later rule supersedes them).
func (in *Inputs) dropAdjust(key string) {
	out := in.Adjustments[:0]
	for _, a := range in.Adjustments {
		if a.Key != key {
			out = append(out, a)
		}
	}
	in.Adjustments = out
}

// parseDebts reads up to MaxDebts rows. Each row is either the compact form
// dN=type,balance,apr,min[,label] or the form fields dNt, dNl, dNb, dNr, dNm.
// Rows with a zero balance are dropped. If no debt keys are present at all
// (and no "dx" marker), the default debts are used.
func parseDebts(in *Inputs, q url.Values) {
	explicit := q.Has("dx")
	for n := 1; n <= MaxDebts; n++ {
		p := "d" + strconv.Itoa(n)
		var typ, label, bal, apr, min string
		if c := first(q, p); c != "" {
			explicit = true
			parts := strings.SplitN(c, ",", 5)
			for len(parts) < 5 {
				parts = append(parts, "")
			}
			typ, bal, apr, min, label = parts[0], parts[1], parts[2], parts[3], parts[4]
		} else {
			if q.Has(p+"t") || q.Has(p+"b") || q.Has(p+"r") || q.Has(p+"m") || q.Has(p+"l") {
				explicit = true
			}
			typ, label, bal, apr, min = first(q, p+"t"), first(q, p+"l"), first(q, p+"b"), first(q, p+"r"), first(q, p+"m")
		}
		if strings.TrimSpace(bal) == "" && strings.TrimSpace(label) == "" {
			continue
		}
		d := Debt{Type: "oth", Label: cleanLabel(label)}
		for _, o := range debtTypes {
			if o.Value == typ {
				d.Type = typ
			}
		}
		d.Balance = in.debtNum(p+"b", "balance", bal, 0, finance.MaxDebtBalance.Dollars(), d.Name())
		if d.Balance <= 0 {
			continue // empty row
		}
		d.APR = math.Round(in.debtNum(p+"r", "APR", apr, 0, finance.MaxDebtAPRPct, d.Name())*100) / 100
		d.Min = in.debtNum(p+"m", "minimum payment", min, 0, finance.MaxDebtBalance.Dollars(), d.Name())
		if d.Min > d.Balance {
			in.adjust(p+"m", "The minimum for %s can't exceed its balance, so we used %s.", d.Name(), fmtMoneyCents(d.Balance))
			d.Min = d.Balance
		}
		d.NeverPaysOff = d.Min <= d.FirstMonthInterest() && d.Min < d.Balance
		in.Debts = append(in.Debts, d)
	}
	// Keys beyond the limit are ignored, but say so.
	for k := range q {
		if n, ok := debtKeyIndex(k); ok && n > MaxDebts {
			in.adjust("debts", "You can enter up to %d debts; extra rows were ignored.", MaxDebts)
			break
		}
	}
	in.debtsSet = explicit
	if !explicit {
		in.Debts = defaultDebts()
	}
}

func fmtYears(n int) string {
	if n == 1 {
		return "1 year"
	}
	return strconv.Itoa(n) + " years"
}

// debtKeyIndex reports the row number of a debt key such as d12 or d12b.
func debtKeyIndex(k string) (int, bool) {
	if len(k) < 2 || k[0] != 'd' {
		return 0, false
	}
	k = strings.TrimRight(k[1:], "tlbrm")
	if k == "" || len(k) > 4 {
		return 0, false
	}
	n, err := strconv.Atoi(k)
	return n, err == nil
}

func (in *Inputs) debtNum(key, what, raw string, lo, hi float64, name string) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	v, ok := parseNumber(raw)
	if !ok {
		in.adjust(key, "We couldn't read the %s for %s, so we used $0.", what, name)
		return 0
	}
	v = roundCents(v)
	if v < lo {
		in.adjust(key, "The %s for %s can't be negative, so we used 0.", what, name)
		return lo
	}
	if v > hi {
		cap := fmtMoney(hi)
		if what == "APR" {
			cap = fmtPct(hi)
		}
		in.adjust(key, "The %s for %s is capped at %s, so we used that.", what, name, cap)
		return hi
	}
	return v
}

// parseNumber accepts plain decimal numbers with optional $, %, commas,
// underscores-free digits and surrounding spaces. It rejects NaN, Inf, hex,
// exponents and anything overly long.
func parseNumber(s string) (float64, bool) {
	if len(s) > maxValueLen {
		return 0, false
	}
	var b strings.Builder
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9', r == '.':
			b.WriteRune(r)
		case r == '-' || r == '+' || r == '\u2212':
			if b.Len() > 0 {
				return 0, false
			}
			if r != '+' {
				b.WriteByte('-')
			}
		case r == ',' || r == '$' || r == '%' || r == ' ':
			_ = i
		default:
			return 0, false
		}
	}
	t := b.String()
	if t == "" || t == "-" || strings.Count(t, ".") > 1 {
		return 0, false
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if v == 0 {
		v = 0 // normalize -0
	}
	return v, true
}

func cleanLabel(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > maxLabelRunes {
		s = strings.TrimSpace(string([]rune(s)[:maxLabelRunes]))
	}
	return s
}

func first(q url.Values, k string) string {
	if v := q[k]; len(v) > 0 {
		return v[0]
	}
	return ""
}

func clip(s string, n int) string {
	s = cleanLabel(s)
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n]) + "…"
	}
	return s
}

func lower(s string) string {
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[n:]
}

func roundCents(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

// Derived snapshot values used for defaults and messages (the finance
// engine is the source of truth for everything shown as a result).

// DebtMinimums is the sum of minimum payments.
func (in *Inputs) DebtMinimums() float64 {
	s := 0.0
	for _, d := range in.Debts {
		s += d.Min
	}
	return roundCents(s)
}

// FreeCashFlow is take-home − essentials − debt minimums (PRD §5.1).
func (in *Inputs) FreeCashFlow() float64 {
	return roundCents(in.TakeHome - in.Rent - in.Essentials - in.DebtMinimums())
}

// babyKeys are the M8 inputs. They ride along in every page's links, so a
// shared link can reveal a pregnancy plan (SEC-M3).
var babyKeys = []string{"bby", "chc", "bco", "bhp", "bot", "lvw", "lvp", "shr", "bfs", "dcf", "fs"}

// HasBabyPlan reports whether any M8 input was explicitly set.
func (in *Inputs) HasBabyPlan() bool {
	for _, k := range babyKeys {
		if in.set[k] {
			return true
		}
	}
	return false
}

// QueryWithoutBaby is Query minus the M8 keys (every other key unchanged).
func (in *Inputs) QueryWithoutBaby() string {
	return in.query(func(k string) bool { return slices.Contains(babyKeys, k) })
}

// Query returns the canonical query string for the scenario: every
// explicitly-set key plus the debts, in a stable order. Links between
// modules use it so that state is preserved.
func (in *Inputs) Query() string { return in.query(nil) }

func (in *Inputs) query(skip func(string) bool) string {
	var b strings.Builder
	add := func(k, v string) {
		if skip != nil && skip(k) {
			return
		}
		if b.Len() > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(url.QueryEscape(v))
	}
	for i := range numFields {
		f := &numFields[i]
		if in.set[f.Key] {
			add(f.Key, formatParam(*f.ptr(in)))
		}
	}
	if in.set["st"] {
		add("st", map[bool]string{true: "sb", false: "av"}[in.Snowball])
	}
	if in.set["real"] {
		add("real", map[bool]string{true: "1", false: "0"}[in.Real])
	}
	if in.set["tgt"] {
		add("tgt", strconv.Itoa(in.Target))
	}
	if in.set["wv"] {
		add("wv", map[bool]string{true: "1", false: "0"}[in.WaiveInterest])
	}
	if in.set["dcf"] {
		add("dcf", map[bool]string{true: "1", false: "0"}[in.DCFSA])
	}
	if in.set["fs"] {
		add("fs", map[bool]string{true: "j", false: "s"}[in.Joint])
	}
	if in.debtsSet {
		if len(in.Debts) == 0 {
			add("dx", "1")
		}
		for i, d := range in.Debts {
			p := "d" + strconv.Itoa(i+1)
			add(p+"t", d.Type)
			if d.Label != "" {
				add(p+"l", d.Label)
			}
			add(p+"b", formatParam(d.Balance))
			add(p+"r", formatParam(d.APR))
			add(p+"m", formatParam(d.Min))
		}
	}
	return b.String()
}

func formatParam(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
