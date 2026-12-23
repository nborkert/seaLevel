package chart_test

import (
	"fmt"
	"strings"

	"github.com/nborkert/seaLevel/internal/chart"
)

func ExampleLine() {
	var now, wait []chart.Point
	a, b := 0.0, 0.0
	for m := 0; m <= 480; m++ {
		now = append(now, chart.Point{X: float64(m), Y: a})
		wait = append(wait, chart.Point{X: float64(m), Y: b})
		a = a*(1+0.07/12) + 500
		if m >= 60 {
			b = b*(1+0.07/12) + 500
		}
	}
	c := chart.LineChart{
		Title:    "Invest now vs. wait 5 years",
		StartAge: 25,
		Series: []chart.Series{
			{Name: "Invest now", Points: now, Fill: true},
			{Name: "Wait 5 years", Points: wait, Dashed: true},
		},
		Gap:     &chart.Gap{A: 0, B: 1, Label: "cost of waiting"},
		Markers: []chart.Marker{{X: 60, Label: "Start investing (wait)"}},
	}
	svg := chart.Line(c) // template.HTML, safe to embed in html/template
	fmt.Println(strings.HasPrefix(string(svg), "<svg"), strings.Contains(string(svg), "cost of waiting"))
	fmt.Println(c.Table().Rows[40])
	// Output:
	// true true
	// [Age 65 $1,312,407 $900,527]
}

func ExampleDonut() {
	c := chart.DonutChart{
		Title:       "50/30/20 budget",
		CenterValue: "$4,200",
		CenterLabel: "take-home / mo",
		Slices: []chart.Slice{
			{Label: "Needs", Value: 2100},
			{Label: "Wants", Value: 1260},
			{Label: "Savings & debt", Value: 840},
		},
	}
	_ = chart.Donut(c)
	for _, r := range c.Table().Rows {
		fmt.Println(r)
	}
	// Output:
	// [Needs $2,100 50%]
	// [Wants $1,260 30%]
	// [Savings & debt $840 20%]
	// [Total $4,200 100%]
}
