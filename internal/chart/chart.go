// Package chart renders accessible, themeable, server-side SVG charts for the
// financial calculator. It uses only the standard library, emits no script,
// no event handlers, no style attributes and no external references, and is
// fully deterministic (same input, same bytes), so output is safe under a
// strict CSP (default-src 'self') and easy to golden-test.
//
// # Chart types
//
//   - [Line]: multi-series line/area chart with month or linear x axes,
//     stacked areas, a shaded "gap" between two series labeled with its dollar
//     amount, vertical annotation markers and end-of-line value labels.
//   - [Bar]: grouped or stacked bars, horizontal or vertical, with an optional
//     "compare to the first category" reference line and deltas.
//   - [Donut]: part-to-whole breakdown with a center label and legend.
//   - [Progress]: goal meter with milestone ticks.
//   - [Timeline]: vertical milestone timeline ("Debt-free: Mar 2031").
//   - [Waterfall]: horizontal waterfall (gross pay → taxes → … → savings).
//
// Every chart type also has a Table method returning a [Table] with the
// underlying data; callers should render it (for example inside a
// <details> element or a visually-hidden region) so screen-reader users and
// people who prefer numbers get the same information.
//
// # Safety
//
// All text is XML-escaped inside this package and truncated to a bounded
// length; numbers are sanitized (NaN and ±Inf become 0, magnitudes are
// clamped to ±1e15) so no NaN/Inf ever reaches the SVG. The returned
// template.HTML is therefore safe to embed directly in html/template output.
//
// # Theming
//
// Output works unstyled (series use the light palette as presentation
// attributes; text, grid lines and axes use currentColor so they follow the
// page's text color). For full light/dark theming, include [CSS] in the
// site's stylesheet (serve it from a static file, it contains no inline
// script). CSS rules beat SVG presentation attributes, so the page wins.
//
// Root element: <svg class="fc-chart fc-<kind>"> where kind is line, bar,
// donut, progress, timeline or waterfall. It sets width="100%" and a viewBox,
// so it scales to its container. The default viewBox is 340 wide, close to
// a phone card, so 13px text stays ≥ 11px at a 360px viewport; set
// Responsive for a separate wide desktop variant.
//
// Custom properties (set on .fc-chart or any ancestor):
//
//	--fc-1 … --fc-8   categorical series colors (fixed order, CVD-validated)
//	--fc-surface      chart background; used for halos, rings and gaps
//	--fc-pos          waterfall increase color   (defaults to --fc-1)
//	--fc-neg          waterfall decrease color   (defaults to --fc-2)
//	--fc-good         goal-complete color in Progress
//
// Classes:
//
//	.fc-f1 … .fc-f8   fill with series color N
//	.fc-l1 … .fc-l8   stroke with series color N
//	.fc-halo          text halo behind labels drawn over data (stroke = surface)
//	.fc-ring          ring around end dots (stroke = surface)
//	.fc-pos .fc-neg   waterfall increase / decrease bars
//	.fc-total         waterfall / subtotal bars (neutral ink)
//	.fc-good          completed progress fill
//	.fc-track         unfilled progress track (currentColor, low opacity)
//	.fc-grid .fc-axis grid lines and baseline (currentColor, low opacity)
//	.fc-muted         secondary text (currentColor at reduced opacity)
//	.fc-hit           transparent hover targets carrying <title> tooltips
//	.fc-rs            Responsive wrapper (a size container) holding
//	.fc-narrow        the 340-wide phone variant and
//	.fc-wide          the 640-wide desktop variant (shown at ≥ 520px)
package chart

import (
	"encoding/xml"
	"hash/fnv"
	"html/template"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Format says how values are printed.
type Format int

const (
	// Currency prints US dollars: $1,234 or compact $1.2k / $3.4M.
	Currency Format = iota
	// Number prints a plain number with thousands separators.
	Number
	// Percent prints a value already expressed in percent units (50 → "50%").
	Percent
)

// Table is the data behind a chart, ready to render as an HTML table.
// Cells are plain, unescaped strings: render them with html/template.
type Table struct {
	Caption string
	Header  []string
	Rows    [][]string
}

// PaletteLight and PaletteDark hold the default light and dark categorical
// colors (slots 1–8). The order is the colorblind-safety mechanism: adjacent
// slots are validated for CVD separation (worst adjacent ΔE 9.0 light /
// 10.1 dark under simulated CVD, ≥ 17 normal vision). Every slot is ≥ 3:1
// against the light card (#ffffff, 4.0–5.6:1) and the dark card (#1b1a25,
// 4.6–6.2:1). Assign slots in order; never cycle past 8.
var (
	PaletteLight = [8]string{"#257de0", "#d4561c", "#00866a", "#a87500", "#d43f82", "#008a17", "#6a4ce2", "#ec4647"}
	PaletteDark  = [8]string{"#338ced", "#e76624", "#00a888", "#d28e05", "#e24d8b", "#0aac23", "#9887ef", "#eb6263"}
)

// CSS is a stylesheet that themes every chart for light and dark mode
// (prefers-color-scheme, plus an explicit [data-theme] toggle on <html>).
// Serve it from a static .css file or concatenate it into the site CSS.
const CSS = `/* financialCalc chart theme (internal/chart) */
.fc-chart{--fc-1:#257de0;--fc-2:#d4561c;--fc-3:#00866a;--fc-4:#a87500;--fc-5:#d43f82;--fc-6:#008a17;--fc-7:#6a4ce2;--fc-8:#ec4647;--fc-surface:#ffffff;--fc-good:#008a17;display:block;width:100%;height:auto;overflow:visible}
@media (prefers-color-scheme:dark){:root:where(:not([data-theme="light"])) .fc-chart{--fc-1:#338ced;--fc-2:#e76624;--fc-3:#00a888;--fc-4:#d28e05;--fc-5:#e24d8b;--fc-6:#0aac23;--fc-7:#9887ef;--fc-8:#eb6263;--fc-surface:#191919;--fc-good:#0aac23}}
:root[data-theme="dark"] .fc-chart{--fc-1:#338ced;--fc-2:#e76624;--fc-3:#00a888;--fc-4:#d28e05;--fc-5:#e24d8b;--fc-6:#0aac23;--fc-7:#9887ef;--fc-8:#eb6263;--fc-surface:#191919;--fc-good:#0aac23}
.fc-f1{fill:var(--fc-1)}.fc-f2{fill:var(--fc-2)}.fc-f3{fill:var(--fc-3)}.fc-f4{fill:var(--fc-4)}
.fc-f5{fill:var(--fc-5)}.fc-f6{fill:var(--fc-6)}.fc-f7{fill:var(--fc-7)}.fc-f8{fill:var(--fc-8)}
.fc-l1{stroke:var(--fc-1)}.fc-l2{stroke:var(--fc-2)}.fc-l3{stroke:var(--fc-3)}.fc-l4{stroke:var(--fc-4)}
.fc-l5{stroke:var(--fc-5)}.fc-l6{stroke:var(--fc-6)}.fc-l7{stroke:var(--fc-7)}.fc-l8{stroke:var(--fc-8)}
.fc-halo,.fc-ring{stroke:var(--fc-surface)}
.fc-pos{fill:var(--fc-pos,var(--fc-1))}.fc-neg{fill:var(--fc-neg,var(--fc-2))}
.fc-good{fill:var(--fc-good)}
.fc-hit:hover{fill:currentColor;fill-opacity:.06}
.fc-rs{container-type:inline-size;width:100%}.fc-rs>.fc-wide{display:none}
@container (min-width:520px){.fc-rs>.fc-narrow{display:none}.fc-rs>.fc-wide{display:block}}
@media (forced-colors:active){.fc-chart [class*="fc-f"],.fc-pos,.fc-neg,.fc-good{fill:CanvasText}.fc-chart [class*="fc-l"]{stroke:CanvasText}.fc-halo,.fc-ring{stroke:Canvas}}
`

const (
	maxLabelRunes = 80
	maxMagnitude  = 1e15
	fontStack     = "system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"
	fsBase        = 14.0
	fsSmall       = 13.0
	fsBig         = 17.0
	// defaultW is the default viewBox width. It is close to the width a
	// chart actually gets on a phone, so text renders near its nominal
	// size (13px → ~11px at a 360px viewport). Use Responsive for a wide
	// desktop variant.
	defaultW = 340.0
	// narrowW / wideW are the two variants emitted when Responsive is set.
	narrowW = 340
	wideW   = 640
	idToken = "\x00ID\x00"
)

// clean returns a finite value clamped to ±maxMagnitude.
func clean(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v > maxMagnitude {
		return maxMagnitude
	}
	if v < -maxMagnitude {
		return -maxMagnitude
	}
	return v
}

// truncate shortens s to n runes, appending an ellipsis when cut. Invalid
// UTF-8 is replaced.
func truncate(s string, n int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// esc XML-escapes s (after truncation) for use in text or attribute values.
// Characters illegal in XML are replaced with U+FFFD by xml.EscapeText.
func esc(s string) string {
	s = truncate(s, maxLabelRunes)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// textW estimates rendered text width in user units.
func textW(s string, fs float64) float64 {
	return float64(utf8.RuneCountInString(s)) * fs * 0.58
}

// textWB estimates the width of bold text (wider than regular).
func textWB(s string, fs float64) float64 {
	return float64(utf8.RuneCountInString(s)) * fs * 0.64
}

// responsive wraps a narrow (phone) and a wide (desktop) rendering of the
// same chart; chart.CSS shows exactly one of them with a container query,
// so each variant keeps text near its nominal size and the narrow one gets
// fewer ticks instead of just shrinking. Without container-query support
// only the narrow variant shows.
func responsive(narrow, wide template.HTML) template.HTML {
	return template.HTML(`<div class="fc-rs"><div class="fc-narrow">`) + narrow +
		template.HTML(`</div><div class="fc-wide">`) + wide + template.HTML(`</div></div>`)
}

// joinDesc builds the <desc> text: the caller's insight sentence first,
// then the explicit Desc or, failing that, the generated data summary.
func joinDesc(summary, desc string, auto func() string) string {
	if desc == "" && auto != nil {
		desc = auto()
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return desc
	}
	if !strings.HasSuffix(summary, ".") && !strings.HasSuffix(summary, "!") && !strings.HasSuffix(summary, "?") {
		summary += "."
	}
	if desc == "" {
		return summary
	}
	return summary + " " + desc
}

// fitText truncates s so its estimated width fits in w.
func fitText(s string, fs, w float64) string {
	n := int(w / (fs * 0.58))
	if n < 2 {
		n = 2
	}
	return truncate(s, n)
}

// f formats a coordinate with at most one decimal place.
func f(v float64) string {
	v = clean(v)
	v = math.Round(v*10) / 10
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// slot returns a 1-based palette slot for an explicit color or position.
func slot(color, index int) int {
	if color >= 1 && color <= 8 {
		return color
	}
	return index%8 + 1
}

// groupThousands inserts commas into a non-negative integer string.
func groupThousands(s string) string {
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

const minus = "−" // U+2212, typographic minus

// formatFull prints a value in full: $12,345 / $45.50 / 1,234 / 12.5%.
func formatFull(v float64, fm Format) string {
	v = clean(v)
	neg := v < 0
	a := math.Abs(v)
	var s string
	switch fm {
	case Percent:
		s = trimZeros(strconv.FormatFloat(math.Round(a*10)/10, 'f', 1, 64)) + "%"
	default:
		r := math.Round(a)
		if fm == Currency && a < 100 && math.Abs(a-r) >= 0.005 {
			c := math.Round(a * 100)
			s = strconv.FormatFloat(math.Floor(c/100), 'f', 0, 64) + "." + pad2(int(math.Mod(c, 100)))
		} else {
			s = groupThousands(strconv.FormatFloat(r, 'f', 0, 64))
		}
		if fm == Currency {
			s = "$" + s
		}
	}
	if neg && s != "$0" && s != "0" && s != "0%" && s != "$0.00" {
		return minus + s
	}
	return s
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func trimZeros(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	return s
}

// formatCompact prints a short value: $950, $12.5k, $1.2M, $3B, 45%.
func formatCompact(v float64, fm Format) string {
	v = clean(v)
	if fm == Percent {
		return formatFull(v, fm)
	}
	a := math.Abs(v)
	unit, suf := 1.0, ""
	switch {
	case a >= 1e12:
		unit, suf = 1e12, "T"
	case a >= 1e9:
		unit, suf = 1e9, "B"
	case a >= 1e6:
		unit, suf = 1e6, "M"
	case a >= 1e4:
		unit, suf = 1e3, "k"
	}
	if suf == "" {
		return formatFull(math.Round(v), fm)
	}
	x := a / unit
	var s string
	if x >= 100 {
		s = strconv.FormatFloat(math.Round(x), 'f', 0, 64)
	} else {
		s = trimZeros(strconv.FormatFloat(math.Round(x*10)/10, 'f', 1, 64))
	}
	// Rounding can roll 999.96k into "1000k"; promote to the next unit.
	if s == "1000" && suf != "T" {
		return formatCompact(math.Copysign(unit*1000, v), fm)
	}
	s += suf
	if fm == Currency {
		s = "$" + s
	}
	if v < 0 {
		s = minus + s
	}
	return s
}

// niceStep returns a "nice" step (1, 2, 2.5, 5 × 10^n) near raw.
func niceStep(raw float64) float64 {
	if raw <= 0 || math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 1
	}
	exp := math.Floor(math.Log10(raw))
	base := math.Pow(10, exp)
	fr := raw / base
	var n float64
	switch {
	case fr <= 1:
		n = 1
	case fr <= 2:
		n = 2
	case fr <= 2.5:
		n = 2.5
	case fr <= 5:
		n = 5
	default:
		n = 10
	}
	return n * base
}

// niceTicks returns evenly spaced round tick values covering [lo, hi],
// always including 0 when the range spans it, with about target ticks.
func niceTicks(lo, hi float64, target int) []float64 {
	lo, hi = clean(lo), clean(hi)
	if lo > hi {
		lo, hi = hi, lo
	}
	if target < 2 {
		target = 2
	}
	if lo == hi {
		switch {
		case lo == 0:
			hi = 1
		case lo > 0:
			lo = 0
		default:
			hi = 0
		}
	}
	step := niceStep((hi - lo) / float64(target-1))
	start := math.Floor(lo/step + 1e-9)
	end := math.Ceil(hi/step - 1e-9)
	if end-start > 50 { // defensive bound
		end = start + 50
	}
	ticks := make([]float64, 0, int(end-start)+1)
	for i := start; i <= end; i++ {
		t := i * step
		if math.Abs(t) < step*1e-9 {
			t = 0
		}
		ticks = append(ticks, t)
	}
	return ticks
}

// tickFormatter returns a label function for an axis whose ticks are given,
// using one consistent style: full under 10,000, compact (k/M) above.
func tickFormatter(ticks []float64, fm Format) func(float64) string {
	maxAbs := 0.0
	for _, t := range ticks {
		maxAbs = math.Max(maxAbs, math.Abs(t))
	}
	if fm == Percent || maxAbs < 1e4 {
		return func(v float64) string {
			if fm == Currency && math.Abs(v) < 100 && v != math.Round(v) {
				return formatFull(v, fm)
			}
			if fm == Percent {
				return formatFull(v, fm)
			}
			return formatFull(math.Round(v), fm)
		}
	}
	unit, suf := 1e3, "k"
	switch {
	case maxAbs >= 1e12:
		unit, suf = 1e12, "T"
	case maxAbs >= 1e9:
		unit, suf = 1e9, "B"
	case maxAbs >= 1e6:
		unit, suf = 1e6, "M"
	}
	dec := 0
	if len(ticks) > 1 {
		step := math.Abs(ticks[1]-ticks[0]) / unit
		for dec < 3 {
			p := step * math.Pow(10, float64(dec))
			if math.Abs(p-math.Round(p)) < 1e-6 {
				break
			}
			dec++
		}
	}
	return func(v float64) string {
		x := math.Abs(v) / unit
		s := trimZeros(strconv.FormatFloat(x, 'f', dec, 64))
		if x == 0 {
			s = "0"
		} else {
			s += suf
		}
		if fm == Currency {
			s = "$" + s
		}
		if v < 0 && x != 0 {
			s = minus + s
		}
		return s
	}
}

// svgDoc assembles the root element. body may contain idToken, which is
// replaced by a deterministic id derived from the content.
func svgDoc(kind string, w, h float64, id, title, desc string, defs, body string) template.HTML {
	if id == "" {
		hs := fnv.New64a()
		hs.Write([]byte(kind))
		hs.Write([]byte{0})
		hs.Write([]byte(title))
		hs.Write([]byte{0})
		hs.Write([]byte(desc))
		hs.Write([]byte{0})
		hs.Write([]byte(body))
		hs.Write([]byte{0})
		hs.Write([]byte(f(w)))
		id = "fc" + strconv.FormatUint(hs.Sum64(), 36)
		if w == wideW { // never collide with the narrow variant
			id += "w"
		}
	} else {
		id = sanitizeID(id)
	}
	var b strings.Builder
	b.Grow(len(body) + len(defs) + 512)
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" class="fc-chart fc-`)
	b.WriteString(kind)
	b.WriteString(`" viewBox="0 0 `)
	b.WriteString(f(w))
	b.WriteByte(' ')
	b.WriteString(f(h))
	b.WriteString(`" width="100%" preserveAspectRatio="xMidYMid meet" role="img" aria-labelledby="`)
	b.WriteString(id + "-t " + id + "-d")
	b.WriteString(`" font-family="` + fontStack + `" font-size="` + f(fsBase) + `" fill="currentColor">`)
	b.WriteString(`<title id="` + id + `-t">` + esc(title) + `</title>`)
	b.WriteString(`<desc id="` + id + `-d">` + escLong(desc) + `</desc>`)
	if defs != "" {
		b.WriteString("<defs>" + defs + "</defs>")
	}
	b.WriteString(body)
	b.WriteString("</svg>")
	return template.HTML(strings.ReplaceAll(b.String(), idToken, id)) // #nosec: all text escaped above
}

// escLong escapes a description, allowing more length than a label.
func escLong(s string) string {
	s = truncate(s, 1200)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// sanitizeID keeps only [A-Za-z0-9_-] and forces a letter prefix.
func sanitizeID(s string) string {
	var b strings.Builder
	b.WriteString("fc-")
	for _, r := range s {
		if r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
		if b.Len() > 64 {
			break
		}
	}
	return b.String()
}

// text writes a <text> element. attrs must be trusted (package-generated).
func text(b *strings.Builder, x, y float64, anchor, attrs, s string) {
	b.WriteString(`<text x="` + f(x) + `" y="` + f(y) + `"`)
	if anchor != "" && anchor != "start" {
		b.WriteString(` text-anchor="` + anchor + `"`)
	}
	if attrs != "" {
		b.WriteString(" " + attrs)
	}
	b.WriteString(">" + esc(s) + "</text>")
}

const (
	attrMuted = `class="fc-muted" fill-opacity="0.72"`
	attrHalo  = `class="fc-halo" stroke="#ffffff" stroke-width="3" stroke-linejoin="round" paint-order="stroke"`
)

// tooltip returns a <title> child for native hover tooltips.
// tooltip is a hover title. Its parts are truncated by the caller, so it
// may be longer than one label (up to maxTipRunes).
func tooltip(s string) string {
	s = truncate(s, maxTipRunes)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return "<title>" + b.String() + "</title>"
}

const maxTipRunes = 200

// legendItem is one swatch + label.
type legendItem struct {
	slot  int
	label string
	line  bool // draw as a line key instead of a square
	dash  bool
	ref   bool // neutral dashed reference-line key (ignores slot)
}

// legend lays items out in rows starting at (x, y) within width w and
// returns the total height used.
func legend(b *strings.Builder, items []legendItem, x, y, w float64) float64 {
	if len(items) == 0 {
		return 0
	}
	const rowH = 18.0
	cx, cy := x, y
	for _, it := range items {
		label := truncate(it.label, 28)
		iw := 16 + textW(label, fsSmall) + 14
		if cx > x && cx+iw > x+w {
			cx = x
			cy += rowH
		}
		if it.ref {
			b.WriteString(`<line x1="` + f(cx) + `" y1="` + f(cy+6) + `" x2="` + f(cx+12) + `" y2="` + f(cy+6) +
				`" stroke="currentColor" stroke-opacity="0.6" stroke-width="1.5" stroke-dasharray="3 2" class="fc-axis"/>`)
		} else if it.line {
			dash := ""
			if it.dash {
				dash = ` stroke-dasharray="4 3"`
			}
			b.WriteString(`<line x1="` + f(cx) + `" y1="` + f(cy+6) + `" x2="` + f(cx+12) + `" y2="` + f(cy+6) +
				`" class="fc-l` + strconv.Itoa(it.slot) + `" stroke="` + PaletteLight[it.slot-1] + `" stroke-width="3" stroke-linecap="round"` + dash + `/>`)
		} else {
			b.WriteString(`<rect x="` + f(cx+1) + `" y="` + f(cy+1) + `" width="10" height="10" rx="2" class="fc-f` +
				strconv.Itoa(it.slot) + `" fill="` + PaletteLight[it.slot-1] + `"/>`)
		}
		text(b, cx+16, cy+10, "", `font-size="`+f(fsSmall)+`" `+attrMuted, label)
		cx += iw
	}
	return cy - y + rowH
}

// fillAttr / strokeAttr return class + fallback presentation attributes.
func fillAttr(s int) string {
	return `class="fc-f` + strconv.Itoa(s) + `" fill="` + PaletteLight[s-1] + `"`
}

func strokeAttr(s int) string {
	return `class="fc-l` + strconv.Itoa(s) + `" stroke="` + PaletteLight[s-1] + `"`
}

// emptyState renders a placeholder chart for missing data.
func emptyState(kind string, w, h float64, id, title, desc string) template.HTML {
	var b strings.Builder
	b.WriteString(`<rect x="0.5" y="0.5" width="` + f(w-1) + `" height="` + f(h-1) + `" rx="8" fill="none" stroke="currentColor" stroke-opacity="0.2" stroke-dasharray="4 4" class="fc-axis"/>`)
	text(&b, w/2, h/2+4, "middle", attrMuted, "No data to chart yet")
	if desc == "" {
		desc = "No data to chart yet."
	}
	return svgDoc(kind, w, h, id, title, desc, "", b.String())
}

// barPath draws a rectangle with radius r rounded only at the data end.
// dir: 'r' (grows right), 'l', 'u' (grows up), 'd'.
func barPath(x, y, w, h, r float64, dir byte) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	switch dir {
	case 'r', 'l':
		r = math.Min(r, math.Min(w, h/2))
	default:
		r = math.Min(r, math.Min(h, w/2))
	}
	x2, y2 := x+w, y+h
	var p string
	switch dir {
	case 'r':
		p = "M" + f(x) + " " + f(y) + "H" + f(x2-r) + "Q" + f(x2) + " " + f(y) + " " + f(x2) + " " + f(y+r) +
			"V" + f(y2-r) + "Q" + f(x2) + " " + f(y2) + " " + f(x2-r) + " " + f(y2) + "H" + f(x) + "Z"
	case 'l':
		p = "M" + f(x2) + " " + f(y) + "H" + f(x+r) + "Q" + f(x) + " " + f(y) + " " + f(x) + " " + f(y+r) +
			"V" + f(y2-r) + "Q" + f(x) + " " + f(y2) + " " + f(x+r) + " " + f(y2) + "H" + f(x2) + "Z"
	case 'u':
		p = "M" + f(x) + " " + f(y2) + "V" + f(y+r) + "Q" + f(x) + " " + f(y) + " " + f(x+r) + " " + f(y) +
			"H" + f(x2-r) + "Q" + f(x2) + " " + f(y) + " " + f(x2) + " " + f(y+r) + "V" + f(y2) + "Z"
	default: // 'd'
		p = "M" + f(x) + " " + f(y) + "V" + f(y2-r) + "Q" + f(x) + " " + f(y2) + " " + f(x+r) + " " + f(y2) +
			"H" + f(x2-r) + "Q" + f(x2) + " " + f(y2) + " " + f(x2) + " " + f(y2-r) + "V" + f(y) + "Z"
	}
	return p
}

func dims(w, h int, dw, dh float64) (float64, float64) {
	W, H := dw, dh
	if w >= 240 && w <= 2000 {
		W = float64(w)
	}
	if h >= 120 && h <= 2000 {
		H = float64(h)
	}
	return W, H
}

// compactScheme returns a value-label formatter with one abbreviation
// scheme per chart (WEB-19.3: no "$20k" next to "$4,000"). When the chart's
// largest magnitude (from vals) reaches 10,000, thousands are abbreviated
// too ("$4k", "$3.9k") so every label of $1,000 or more uses k/M/B/T; values
// under $1,000 stay in full ("$426"). Charts that stay under 10,000 print
// every label in full.
func compactScheme(vals []float64, fm Format) func(float64) string {
	maxAbs := 0.0
	for _, v := range vals {
		maxAbs = math.Max(maxAbs, math.Abs(clean(v)))
	}
	if fm == Percent {
		return func(v float64) string { return formatCompact(v, fm) }
	}
	if maxAbs < 1e4 {
		return func(v float64) string { return formatFull(math.Round(clean(v)), fm) }
	}
	return func(v float64) string {
		v = clean(v)
		a := math.Abs(v)
		if a < 1000 || a >= 1e4 {
			return formatCompact(v, fm)
		}
		s := trimZeros(strconv.FormatFloat(math.Round(a/100)/10, 'f', 1, 64))
		s += "k"
		if fm == Currency {
			s = "$" + s
		}
		if v < 0 {
			s = minus + s
		}
		return s
	}
}
