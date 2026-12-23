# internal/chart

Standard-library-only, server-side SVG charts for the financial calculator. Every
function returns `template.HTML` that is safe to embed directly in `html/template`:
all text is XML-escaped and truncated inside the package, numbers are sanitized
(NaN/±Inf → 0, clamped to ±1e15), and the output has no `<script>`, no event
handlers, no `style` attributes and no external references (works under
`default-src 'self'`). Output is deterministic, so it is golden-test friendly.

## Charts

| Function | Use it for |
|---|---|
| `Line(LineChart)` | balances over time; "invest now vs. wait" with a shaded, labeled gap; stacked contributions vs. growth; markers like "Debt-free: Mar 2031" |
| `Bar(BarChart)` | grouped or stacked bars, horizontal (mobile-friendly) or vertical; `Compare` labels each category's difference from the first |
| `Donut(DonutChart)` | 50/30/20 budget, where your paycheck goes (≤ 8 slices, rest folds into "Other") |
| `Progress(ProgressChart)` | emergency-fund meter with milestone ticks |
| `Timeline(TimelineChart)` | vertical milestone timeline with dates/ages and time between events |
| `Waterfall(WaterfallChart)` | gross pay → taxes → take-home → rent → loans → saved |

Every chart type has a `Table() chart.Table` method (`Caption`, `Header`, `Rows`
of plain strings). **Render it** next to the chart (e.g. in a `<details>` or a
visually-hidden block) so screen-reader users get the data. The SVG itself has
`role="img"`, `<title>` and a generated `<desc>` summary (override with `Desc`),
plus native `<title>` hover tooltips on bars, slices and yearly columns.

## Usage

```go
import "github.com/nborkert/seaLevel/internal/chart"

c := chart.LineChart{
    Title:    "Invest now vs. wait 5 years",
    StartAge: 25, // x is months from now; axis shows ages
    Series: []chart.Series{
        {Name: "Invest now", Points: now, Fill: true},
        {Name: "Wait 5 years", Points: wait, Dashed: true},
    },
    Gap:     &chart.Gap{A: 0, B: 1, Label: "cost of waiting"}, // shows "+$412k"
    Markers: []chart.Marker{{X: 60, Label: "Start investing (wait)"}},
}
data := map[string]any{"Chart": chart.Line(c), "Table": c.Table()}
```

```html
<figure>
  {{.Chart}}
  <details><summary>Show the numbers</summary>
    <table><caption>{{.Table.Caption}}</caption>
      <tr>{{range .Table.Header}}<th scope="col">{{.}}</th>{{end}}</tr>
      {{range .Table.Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}
    </table>
  </details>
</figure>
```

### Options added in the QA fix round (all optional, zero value = old behaviour)

| Field | On | What it does |
|---|---|---|
| `Summary string` | every chart | The insight sentence. It leads the `<desc>`, followed by `Desc` or the generated data summary (WEB-15). |
| `Responsive bool` | every chart | Emits a 340-wide phone variant and a 640-wide desktop variant in `<div class="fc-rs">…</div>`. `chart.CSS` shows one of them with a container query (≥ 520px container → wide). `Width` is ignored. Recommended for every chart (WEB-11). |
| `EndLabelTotal bool` | `LineChart` | On a stacked chart, the top band's end label shows the stack total (WEB-16). |
| `RefLines []RefLine{Value, Label}` | `BarChart` | Dashed reference values on the value axis. Horizontal charts label them above the rows; vertical charts name them in the legend. |
| `CatMarkers []CatMarker{At, Label}` | `BarChart` | A position between categories, e.g. break-even: `At: 1.6` sits 60% of the way from the 2nd to the 3rd category. Horizontal charts draw a labeled dashed rule in the gap before row `ceil(At)` (WEB-14). |
| `Overlays []Overlay{Category, From, To, Label, Color}` | `BarChart` (horizontal) | A hatched, outlined band over the value range `[From, To]` of one row, e.g. the "Shortfall" beyond take-home when spending exceeds income (M8). The value axis extends to include it; `Label` is drawn on the right of the row's label lane and is the band's tooltip (it names the amount, so the amount isn't repeated). `Color` 0 = slot 8. Ignored on vertical charts. |
| `BarSeries.Missing []bool` | `BarChart` | Omits one series' bar for a category: no bar, value label or tooltip, and "—" in the table (it counts as 0 in totals). M8 uses it for the "Now" timing row, where there is no saving to show. |
| `WrapLabels bool` | `BarChart` (horizontal) | A row label that doesn't fit wraps onto a second line (after ": ", ", " or a space) instead of being cut. Charts whose labels fit render unchanged. |
| `LabelLane bool` | `WaterfallChart` | When any step label wouldn't fit the side column (typically the narrow variant), every label goes on its own line above its bar, full width. Layouts that fit render unchanged. |
| `Series.Overlay bool` | `LineChart` | Unstacked line on top of a stacked chart (see below). |

With `Responsive`, the wide variant gets its own element ids (`ID+"-w"`, or a distinct derived id), so a page never repeats an id. Value labels use one abbreviation scheme per chart: once a chart's range reaches $10,000, every label of $1,000 or more is abbreviated (`$4k`, `$3.9k`, `$741k`, `$1.3M`), and amounts under $1,000 stay in full. A `StartYear` axis also labels the starting year when the tick step would skip it and it fits.

Layout rules: in horizontal bars, every category gets a label lane above its bars (name on the left; the `Compare` delta, or "baseline" for the first row, on the right). Grid, zero, compare and reference rules are drawn only across the bar bands, never through a lane, and value labels move past a dashed rule rather than sit on it. Line end labels with the same text at the same height merge into one label ("$0"), and they stay within the plot. A series that ends early is labeled beside its own dot (or not at all when it ends at $0). The gap label goes inside the gap where it fits, otherwise in the nearest free space that no curve or marker crosses. Narrow charts get fewer y and x ticks (simplify, don't just scale).

Conventions: x for `XMonths` (default) is months from now (0 = now), labeled
Now/5y/10y, by age (`StartAge`) or calendar year (`StartYear`); `XLinear` is a plain
number axis. On a `Stacked` chart, a series with `Overlay: true` is drawn unstacked as a
line on top (e.g. a dashed baseline total over per-debt bands) and is excluded from the
stack and the table's Total column. `Format` is `Currency` (default), `Number` or `Percent` (values already
in percent units). Colors are palette slots 1–8 (`Color: 0` = by position); keep a
scenario's slot stable across charts.

## Theming (web layer)

Charts render acceptably unstyled (series use the light palette; text, grid and
axes use `currentColor`). For full light/dark theming, add `chart.CSS` to the site
stylesheet (it is a constant — write it into `static/` or concatenate it; it has no
inline script and no `url()`). It honours `prefers-color-scheme` and an explicit
`<html data-theme="dark|light">` toggle, and `forced-colors`.

Palette (light / dark): `#257de0 #d4561c #00866a #a87500 #d43f82 #008a17 #6a4ce2 #ec4647` /
`#338ced #e76624 #00a888 #d28e05 #e24d8b #0aac23 #9887ef #eb6263`. Every slot is ≥ 3:1 against
the light card `#ffffff` (4.0–5.6) and the dark card `#1b1a25` (4.6–6.2). Adjacent slots pass
the dataviz CVD validator (worst adjacent ΔE 9.0 light / 10.1 dark).

Custom properties: `--fc-1` … `--fc-8` (categorical, CVD-validated order),
`--fc-surface` (chart background: halos, rings — **set this to your card/page
background**), `--fc-pos`, `--fc-neg` (waterfall), `--fc-good` (completed goal).

Classes: `.fc-chart` + `.fc-line|bar|donut|progress|timeline|waterfall` (root),
`.fc-f1…8` (fill), `.fc-l1…8` (stroke), `.fc-halo`, `.fc-ring`, `.fc-pos`,
`.fc-neg`, `.fc-total`, `.fc-good`, `.fc-track`, `.fc-grid`, `.fc-axis`,
`.fc-muted`, `.fc-hit` (hover targets), and for `Responsive` output `.fc-rs` (wrapper, a size
container), `.fc-narrow`, `.fc-wide`. Keep the wrapper a block-level child of the card so the
container query sees the card's content width.

Without `Responsive`, the SVG uses `width="100%"` with a 340-unit-wide viewBox. Chart text is
13–14 units, which renders at about 11px or more in a 290px-wide card (a 360px phone). On wide
screens either use `Responsive` or cap the container (e.g. `max-width: 560px`) so the text
doesn't grow too large.

## Visual review

```sh
CHART_GALLERY=1 go test -run TestWriteGallery ./internal/chart/
# optional: CHART_GALLERY_OUT=/path/gallery.html
```
writes `chart-gallery.html` and `chart-gallery-dark.html` (`data-theme="dark"`). Every sample
is `Responsive`, and the QA reproductions (M5 delays, M2 strategy, M4 sensitivity with break-even,
"$0" end labels, stacked total) and the hostile-input cases are included. Open them at
390px and 1280px.
