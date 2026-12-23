# Sea Level

A cinematic, animated version of First Paycheck Planner (`../financialCalc`).
It has the same eight calculators and the same finance engine. The picture is
different: every result is a living seascape, and **the water's surface is
always $0**.

```sh
make run          # http://localhost:8090
make check        # gofmt, vet, tests
```

It needs Go 1.27+ and a browser with WebGL2. There are no dependencies and no
build step. It is a separate project: nothing here changes the original.

## The eight scenes

The day moves on as you go from one calculator to the next.

| Calculator | Scene | How to read it |
|---|---|---|
| Snapshot | Dawn, a paycheck waterfall | Each drop is a bill. What clears the last ledge is your free cash. |
| Debt payoff | Sunrise over a range | Each ridge is a debt, stacked. The sun stands over your debt-free date; the hazy range is minimums only. |
| 401(k) match | Midday, an island and a mirage | The island is the match you get, invested. The mirage is what you leave behind. |
| Pay or invest | Afternoon, two currents | Net worth. Under water, you owe more than you own. |
| Cost of waiting | Golden hour, two swells | The front swell is the one that waited. |
| Emergency fund | Storm and lighthouse | The headland is your savings. The lighthouse stands where you reach the target. |
| Loan plans | Dusk, two ranges | One range for each plan's balance. |
| Baby budget | A night passage | The moon marks the arrival. Below the surface, you're borrowing. |

Move the pointer over a scene (or Tab to it and use the arrow keys) to sail the
boat to any date and read the exact figures. Levers reshape the scene as you
drag. "All your numbers" opens every other input.

## Where the numbers come from

- `internal/finance` is an unmodified copy of the original engine.
- `internal/web/scene.go` samples the engine's month-by-month series. It adds
  no financial math. The island on the match page is the engine's result at a
  0% contribution minus its result at yours.
- `internal/web/static/scene.js` only scales, eases and draws those values.
- `internal/web/scene_test.go` checks the drawn values against the engine.

The vertical scale holds still while you make small changes, so the land moves
and not the ruler. The colored lines are exact; the rock just below them is
slightly broken for looks, and never rises above the line.

## Files

```
cmd/server/              server, same settings as the original
internal/finance/        the engine (copied)
internal/chart/          SVG charts used under the surface (copied)
internal/web/scene.go    engine results -> scene data
internal/web/static/     world.js (palettes, shaders), scene.js (director),
                         app.js (live updates), style.css, fonts/
```

## Good to know

- Motion: "Pause motion" stops it, and `prefers-reduced-motion` starts it paused.
- On a slow GPU the scene lowers its resolution to stay smooth.
- Without JavaScript the forms, sentences, charts and tables still work.
  Without WebGL2 the scene falls back to simple line drawings.
- Privacy and security headers are the same as the original's: no cookies, no
  storage of your numbers, and a strict content security policy.
- Fonts are Brygada 1918 and Hanken Grotesk, bundled under the SIL Open Font
  License (`internal/web/static/fonts/`).

Educational tool only, not financial, tax, investment or legal advice.
