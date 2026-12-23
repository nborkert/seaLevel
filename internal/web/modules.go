package web

import (
	"html/template"

	"github.com/nborkert/seaLevel/internal/chart"
)

// Module is one calculator page.
type Module struct {
	ID       string
	Num      int
	Path     string
	Short    string // nav label
	Title    string // page heading
	Question string // the "what if" the page answers
	// Primary lists the field keys shown at the top of this module's form.
	// Special keys: "st" (strategy), "real" (today's dollars), "tgt" (M4 target).
	Primary []string
	// More lists field keys shown in a collapsed "More assumptions" group,
	// introduced by MoreLede.
	More     []string
	MoreLede string
	// ShareNote is added to the "Save or share" privacy warning.
	ShareNote string
	// DebtsOpen shows the debt editor as its own open section.
	DebtsOpen bool
	// Dock lists the levers shown on the water, under the scene. The rest
	// of the form is in the "All your numbers" drawer.
	Dock  []string
	build func(s *Server, in *Inputs) *Results
}

var modules = []*Module{
	{ID: "snapshot", Num: 1, Path: "/", Dock: []string{"th", "rent", "ess"}, Short: "Snapshot", Title: "Your money snapshot",
		Question: "Where does my paycheck actually go?",
		Primary:  []string{"th", "rent", "ess", "cash", "inv", "sal", "k", "mr", "mc"}, DebtsOpen: true},
	{ID: "debts", Num: 2, Path: "/debts", Dock: []string{"x", "lump", "st"}, Short: "Debt payoff", Title: "Debt payoff planner",
		Question: "When will I be debt-free, and how do I get there sooner?",
		Primary:  []string{"x", "st", "lump", "lm"}, DebtsOpen: true},
	{ID: "match", Num: 3, Path: "/match", Dock: []string{"k", "yrs", "ret"}, Short: "401(k) match", Title: "Employer match check",
		Question: "Am I leaving free money on the table?",
		Primary:  []string{"sal", "k", "mr", "mc", "yrs", "ret", "sg", "real", "inf"}},
	{ID: "invest", Num: 4, Path: "/pay-or-invest", Dock: []string{"px", "hz", "ret"}, Short: "Pay or invest", Title: "Pay extra or invest?",
		Question: "Should my extra money go to a loan or to investing?",
		Primary:  []string{"tgt", "px", "hz", "ret", "real", "inf"}},
	{ID: "waiting", Num: 5, Path: "/cost-of-waiting", Dock: []string{"dly", "mi", "age"}, Short: "Cost of waiting", Title: "The cost of waiting",
		Question: "What does \u201cI'll start investing later\u201d really cost?",
		Primary:  []string{"mi", "age", "tage", "dly", "inv", "ret", "real", "inf"}},
	{ID: "emergency", Num: 6, Path: "/emergency-fund", Dock: []string{"sv", "em", "apy"}, Short: "Emergency fund", Title: "Emergency fund builder",
		Question: "When will I have a real cushion?",
		Primary:  []string{"em", "sv", "apy", "cash", "rent", "ess"}},
	{ID: "loans", Num: 7, Path: "/student-loans", Dock: []string{"agi", "dep", "ig"}, Short: "Loan plans", Title: "Student loan payment estimate",
		Question: "Standard 10-year plan or the new income-based RAP?",
		Primary:  []string{"agi", "dep", "ig", "wv", "sal"}},
	{ID: "baby", Num: 8, Path: "/baby", Dock: []string{"bby", "chc", "lvw"}, Short: "Baby budget", Title: "Planning for a baby",
		Question:  "What would a baby do to my budget, and how much should I save first?",
		Primary:   []string{"bby", "chc", "bco", "bhp", "bot", "lvw", "lvp", "shr"},
		More:      []string{"bfs", "dcf", "fs", "agi"},
		MoreLede:  "Money already set aside, a Dependent Care FSA, filing status and income.",
		ShareNote: babyShareNote},
}

func moduleByID(id string) *Module {
	for _, m := range modules {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// snapshotKeys are the M1 fields shared by every module.
var snapshotKeys = []string{"sal", "th", "rent", "ess", "cash", "inv", "k", "mr", "mc"}

// Insight is a sentence with one emphasized phrase, e.g.
// "You'd be debt-free " + "14 months sooner" + ".".
type Insight struct {
	Pre, Strong, Post string
}

// Text returns the plain sentence.
func (i Insight) Text() string { return i.Pre + i.Strong + i.Post }

// Stat is a headline number tile.
type Stat struct {
	Label, Value, Sub string
	Tone              string // "", "good", "warn", "bad"
}

// Notice is a callout (warning, success, info), optionally with a link.
type Notice struct {
	Tone     string // "good", "warn", "info"
	Text     string
	Href     string
	LinkText string
	Glossary string // optional glossary popover id suffix (g-<Glossary>)
	Term     string // what the glossary button explains
}

// Figure is one chart (or a small multiple of charts) with its insight
// sentence and data tables.
type Figure struct {
	ID      string
	Title   string
	Insight Insight
	Charts  []Panel
	Note    string
}

// Panel is one chart and its data table.
type Panel struct {
	Label string        // optional small heading for small multiples
	Chart template.HTML // from internal/chart only
	Table chart.Table
}

// LadderStep is one rung of the next-dollar ladder (M1).
type LadderStep struct {
	Num     int
	Title   string
	Detail  string
	Done    bool
	Current bool
	Href    string
	Link    string
}

// MethodItem is one line of "How we calculate this".
type MethodItem struct {
	Term, Detail string
}

// Results is everything a module shows below the form. It is also the
// fragment swapped in by app.js.
type Results struct {
	// Scene is the animated seascape's data (scene.go). Same engine result
	// as everything below it.
	Scene *Scene
	// Disclaimer is a module-specific disclaimer shown above the results
	// (in addition to the site footer).
	Disclaimer string
	Headline   Insight
	Tone       string // "good", "warn", "info"
	Stats      []Stat
	Notices    []Notice
	// After holds informational notices shown below the figures.
	After      []Notice
	Ladder     []LadderStep
	Figures    []Figure
	Method     []MethodItem
	ReturnNote bool // show "Returns are not guaranteed" near investment charts
	Sources    []Source
	Next       *Link
}

// Source cites a data constant.
type Source struct {
	What, Value, URL, Verified string
}

// Link is an internal link carrying the scenario query string.
type Link struct {
	Label, Href, Sub string
}
