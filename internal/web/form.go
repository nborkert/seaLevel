package web

import (
	"math"
	"strconv"
)

type option struct {
	Value, Label string
}

// selOption is an option with selection state for templates.
type selOption struct {
	Value, Label string
	Selected     bool
}

// FieldView is one rendered form control.
type FieldView struct {
	Key, ID, Label, Help string
	Control              string // "text", "range", "radio", "check", "select"
	Value, Display       string // raw input value; formatted value for <output>
	Prefix, Suffix       string
	Min, Max, Step       string
	Placeholder          string
	Options              []selOption
	Checked              bool
	Msg                  string // adjustment / validation message
	Note                 string // informational note (not an adjustment)
	Glossary             string
	// Slider: a JS-enhanced range control paired with the text input. The
	// text input carries the name (exact value, works without JS); the
	// range has no name, so a shared off-step value is never snapped.
	Slider                          bool
	SliderMin, SliderMax, SliderVal string
	ValueText                       string // aria-valuetext, e.g. "$200 a month"
	Per                             string // spoken unit suffix, e.g. " a month"
}

// HasMsg reports whether the field has an adjustment message.
func (f FieldView) HasMsg() bool { return f.Msg != "" }

// DebtRow is one row of the debt editor.
type DebtRow struct {
	N                          int
	Types                      []selOption
	Label, Balance, APR, Min   string
	Error                      string
	Msgs                       []string
	Blank                      bool
	BalanceMsg, APRMsg, MinMsg string
}

// FormSection groups fields; Collapsible sections render as <details>.
type FormSection struct {
	ID          string
	Title       string
	Lede        string
	Collapsible bool
	Open        bool
	Fields      []FieldView
	Debts       []DebtRow
	DebtsMsg    string
	ShowDebts   bool
}

// Form is the one shared scenario form.
type Form struct {
	Action string
	// Dock holds the levers shown under the scene.
	Dock     []FieldView
	Sections []FormSection
	Hidden   []option
}

func (s *Server) buildForm(m *Module, in *Inputs) *Form {
	f := &Form{Action: m.Path}
	primary := map[string]bool{}
	sec := FormSection{ID: "f-main", Title: "Other assumptions"}
	if m.ID == "snapshot" {
		sec.Title, sec.Lede = "More of your numbers", "Enter them once. Every calculator uses them."
	}
	for _, k := range m.Dock {
		primary[k] = true
		f.Dock = append(f.Dock, fieldView(k, in))
	}
	for _, k := range m.Primary {
		if !primary[k] {
			primary[k] = true
			sec.Fields = append(sec.Fields, fieldView(k, in))
		}
	}
	if len(sec.Fields) > 0 {
		f.Sections = append(f.Sections, sec)
	}
	if len(m.More) > 0 {
		more := FormSection{ID: "f-more", Title: "More assumptions", Collapsible: true, Lede: m.MoreLede}
		for _, k := range m.More {
			primary[k] = true
			fv := fieldView(k, in)
			if k == "agi" && m.ID == "baby" {
				fv.Help += " Use household AGI if you file jointly."
			}
			more.Fields = append(more.Fields, fv)
			if fv.Msg != "" {
				more.Open = true
			}
		}
		f.Sections = append(f.Sections, more)
	}

	debts := FormSection{ID: "f-debts", Title: "Your debts", ShowDebts: true,
		Lede: "Up to 8. Set a balance to 0 to remove a row.", Debts: debtRows(in), DebtsMsg: in.MessageFor("debts")}
	if m.DebtsOpen {
		f.Sections = append(f.Sections, debts)
	}
	snap := FormSection{ID: "f-snap", Title: "Your snapshot", Collapsible: true,
		Lede: "Shared by every calculator. Change it here or on the Snapshot page."}
	for _, k := range snapshotKeys {
		if !primary[k] {
			snap.Fields = append(snap.Fields, fieldView(k, in))
		}
	}
	if !m.DebtsOpen {
		snap.ShowDebts, snap.Debts, snap.DebtsMsg = true, debts.Debts, debts.DebtsMsg
	}
	// Open the collapsed section if something inside it needs attention.
	for _, fv := range snap.Fields {
		if fv.Msg != "" {
			snap.Open = true
		}
	}
	for _, r := range snap.Debts {
		if r.Error != "" || len(r.Msgs) > 0 {
			snap.Open = true
		}
	}
	if len(snap.Fields) > 0 || snap.ShowDebts {
		f.Sections = append(f.Sections, snap)
	}

	// Carry every other module's explicitly-set values as hidden inputs so
	// that state survives a JS-free submit.
	isSnap := map[string]bool{}
	for _, k := range snapshotKeys {
		isSnap[k] = true
	}
	for _, nf := range numFields {
		if !primary[nf.Key] && !isSnap[nf.Key] && in.IsSet(nf.Key) {
			v := *nf.ptr(in)
			f.Hidden = append(f.Hidden, option{nf.Key, inputValue(v, nf.Unit)})
		}
	}
	if !primary["st"] && in.IsSet("st") {
		f.Hidden = append(f.Hidden, option{"st", map[bool]string{true: "sb", false: "av"}[in.Snowball]})
	}
	if !primary["real"] && in.IsSet("real") {
		f.Hidden = append(f.Hidden, option{"real", map[bool]string{true: "1", false: "0"}[in.Real]})
	}
	if !primary["wv"] && in.IsSet("wv") {
		f.Hidden = append(f.Hidden, option{"wv", map[bool]string{true: "1", false: "0"}[in.WaiveInterest]})
	}
	if !primary["dcf"] && in.IsSet("dcf") {
		f.Hidden = append(f.Hidden, option{"dcf", map[bool]string{true: "1", false: "0"}[in.DCFSA]})
	}
	if !primary["fs"] && in.IsSet("fs") {
		f.Hidden = append(f.Hidden, option{"fs", map[bool]string{true: "j", false: "s"}[in.Joint]})
	}
	if !primary["tgt"] && in.IsSet("tgt") {
		f.Hidden = append(f.Hidden, option{"tgt", strconv.Itoa(in.Target)})
	}
	f.Hidden = append(f.Hidden, option{"dx", "1"})
	return f
}

func fieldView(key string, in *Inputs) FieldView {
	fv := FieldView{Key: key, ID: "in-" + key, Msg: in.MessageFor(key), Note: in.NoteFor(key)}
	switch key {
	case "st":
		fv.Label, fv.Control = "Payoff order", "radio"
		fv.Help = "Avalanche pays the highest APR first (less interest). Snowball pays the smallest balance first (quicker wins)."
		fv.Options = []selOption{
			{Value: "av", Label: "Avalanche", Selected: !in.Snowball},
			{Value: "sb", Label: "Snowball", Selected: in.Snowball},
		}
		return fv
	case "real":
		fv.Label, fv.Control, fv.Checked, fv.Value = "Show in today's dollars", "check", in.Real, "1"
		fv.Help = "Adjusts future amounts for inflation so they're easier to picture."
		return fv
	case "wv":
		fv.Label, fv.Control, fv.Checked, fv.Value = "Include the RAP interest waiver", "check", in.WaiveInterest, "1"
		fv.Help = "On-time RAP payments that don't cover the interest have the rest waived, so the balance doesn't grow. Off by default while the final rule is confirmed."
		return fv
	case "dcf":
		fv.Label, fv.Control, fv.Checked, fv.Value = "My employer offers a Dependent Care FSA, and I'd use it", "check", in.DCFSA, "1"
		fv.Help = "Pre-tax dollars for childcare, up to $7,500 a household in 2026. Ask HR; not every employer offers one."
		return fv
	case "fs":
		fv.Label, fv.Control = "Tax filing status", "radio"
		fv.Help = "Only the tax-credit income limits use this."
		fv.Options = []selOption{
			{Value: "s", Label: "Single or head of household", Selected: !in.Joint},
			{Value: "j", Label: "Married filing jointly", Selected: in.Joint},
		}
		return fv
	case "tgt":
		fv.Label, fv.Control = "Which debt?", "select"
		fv.Options = []selOption{{Value: "0", Label: "Example: $30,000 student loan at 6.39%", Selected: in.Target == 0}}
		for i, d := range in.Debts {
			fv.Options = append(fv.Options, selOption{
				Value:    strconv.Itoa(i + 1),
				Label:    d.Name() + " (" + fmtMoney(d.Balance) + " at " + fmtPct(d.APR) + ")",
				Selected: in.Target == i+1,
			})
		}
		return fv
	}
	nf := fieldByKey[key]
	if nf == nil {
		return fv
	}
	v := *nf.ptr(in)
	fv.Label, fv.Help, fv.Glossary = nf.Label, nf.Help, nf.Glossary
	fv.Value = inputValue(v, nf.Unit)
	fv.Min = formatParam(nf.Min)
	fv.Max = formatParam(nf.Max)
	fv.Step = nf.Step
	switch nf.Unit {
	case unitMoney:
		fv.Prefix = "$"
		fv.Display = fmtMoney(v)
		if math.Abs(v-math.Round(v)) > 0.001 {
			fv.Display = fmtMoneyCents(v)
		}
	case unitPercent:
		fv.Suffix = "%"
		fv.Display = fmtPct(v)
	default:
		fv.Display = inputValue(v, nf.Unit)
	}
	fv.Control = "text"
	if nf.Slider {
		fv.Slider = true
		fv.SliderMin = formatParam(nf.Min)
		fv.SliderMax = formatParam(nf.SliderMax)
		fv.SliderVal = inputValue(math.Max(nf.Min, math.Min(v, nf.SliderMax)), nf.Unit)
		if fv.Step == "" {
			fv.Step = "1"
		}
		fv.ValueText = fv.Display + nf.Per
		fv.Per = nf.Per
	}
	if key == "agi" && !in.IsSet("agi") {
		fv.Value = ""
		fv.Placeholder = inputValue(in.Salary, unitMoney)
	}
	return fv
}

func debtRows(in *Inputs) []DebtRow {
	rows := make([]DebtRow, 0, MaxDebts)
	mk := func(n int, typ string) DebtRow {
		r := DebtRow{N: n}
		for _, o := range debtTypes {
			r.Types = append(r.Types, selOption{Value: o.Value, Label: o.Label, Selected: o.Value == typ})
		}
		return r
	}
	for i, d := range in.Debts {
		n := i + 1
		p := "d" + strconv.Itoa(n)
		r := mk(n, d.Type)
		r.Label = d.Label
		r.Balance = inputValue(d.Balance, unitMoney)
		r.APR = inputValue(d.APR, unitPercent)
		r.Min = inputValue(d.Min, unitMoney)
		r.BalanceMsg, r.APRMsg, r.MinMsg = in.MessageFor(p+"b"), in.MessageFor(p+"r"), in.MessageFor(p+"m")
		if d.NeverPaysOff {
			r.Error = "This payment never pays the debt off. It needs to be more than " +
				fmtMoneyCents(d.FirstMonthInterest()) + " a month (the interest)."
		}
		rows = append(rows, r)
	}
	if len(rows) < MaxDebts {
		r := mk(len(rows)+1, "cc")
		r.Blank = true
		rows = append(rows, r)
	}
	return rows
}
