package report

import (
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"

	"github.com/brofoe/elevation-engine/study"
)

// evacLine is one evacuation curve of the chart and the workbook.
type evacLine struct {
	class, name string
	ev          study.Evacuation
}

// evacLines lists the curves shown (ADR-0027): the judged evacuation, the
// same with every car when firefighters hold some, and on standby power.
// It is empty for results without a curve.
func evacLines(sf study.Safety) []evacLine {
	ev := sf.Evacuation
	if len(ev.Curve) != 20 {
		return nil
	}
	name := fmt.Sprintf("Every car (%d)", ev.Cars)
	if ev.Held > 0 {
		name = fmt.Sprintf("%d held for firefighters, %d carrying", ev.Held, ev.Cars)
	}
	ss := []evacLine{{"s1", name, ev}}
	if all := sf.EvacuationAllCars; ev.Held > 0 && len(all.Curve) == 20 {
		ss = append(ss, evacLine{"s2", fmt.Sprintf("Every car (%d)", all.Cars), all})
	}
	if pl := sf.PowerLoss; pl.StandbyCars > 0 && len(pl.Evacuation.Curve) == 20 {
		ss = append(ss, evacLine{"s3", fmt.Sprintf("Standby power, %s of each group", plural(pl.StandbyCars, "car")), pl.Evacuation})
	}
	return ss
}

// evacChart draws the evacuation curves for the printed report (ADR-0027):
// the share of occupants at the lobby against minutes for the judged
// evacuation, the same with every car, and on standby power, with the fire
// engineer's target. It mirrors the Simulate tab's chart, so the code
// official sees what the architect saw. The numbers are in the safety
// table above it, which serves as its table view. It returns "" for results
// without a curve.
func evacChart(sf study.Safety, target float64) template.HTML {
	ss := evacLines(sf)
	if len(ss) == 0 {
		return ""
	}

	// The time axis ends just past the slowest finished run and the target,
	// on a round step.
	top := math.Max(1, target)
	finished := false
	for _, s := range ss {
		if s.ev.Complete {
			top, finished = math.Max(top, s.ev.Minutes100), true
		}
	}
	if !finished {
		for _, s := range ss {
			top = math.Max(top, s.ev.Minutes100)
		}
	}
	raw := top / 4
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step := 10 * mag
	for _, k := range []float64{1, 2, 5} {
		if k*mag >= raw {
			step = k * mag
			break
		}
	}
	xmax := math.Ceil(top*1.04/step) * step

	const W, H, L, R, T, B = 720.0, 220.0, 40.0, 16.0, 26.0, 26.0
	pw, ph := W-L-R, H-T-B
	x := func(m float64) float64 { return L + math.Min(m, xmax)/xmax*pw }
	y := func(p float64) float64 { return T + ph - p/100*ph }
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }
	mins := func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) + " min" }
	esc := template.HTMLEscapeString

	var b strings.Builder
	label := make([]string, len(ss))
	b.WriteString(`<div class="chart"><ul>`)
	for i, s := range ss {
		out := mins(s.ev.Minutes100)
		switch {
		case s.ev.Cars == 0:
			out = "no car for occupants"
		case !s.ev.Complete:
			out = "not finished in " + mins(s.ev.Minutes100)
		}
		label[i] = s.name + ": " + out
		if s.ev.Complete {
			label[i] = s.name + ": everyone out in " + out
		}
		fmt.Fprintf(&b, `<li><i class="%s"></i>%s <b>%s</b></li>`, s.class, esc(s.name), esc(out))
	}
	aria := "Share of occupants at the lobby against minutes. " + strings.Join(label, "; ")
	if target > 0 {
		aria += fmt.Sprintf("; target %s min", strconv.FormatFloat(target, 'f', -1, 64))
	}
	fmt.Fprintf(&b, `</ul><svg viewBox="0 0 %.0f %.0f" role="img" aria-label="%s">`, W, H, esc(aria))
	for _, p := range []float64{50, 90, 100} {
		fmt.Fprintf(&b, `<line class="gl" x1="%.0f" x2="%.0f" y1="%s" y2="%s"/><text x="%.0f" y="%s" text-anchor="end">%.0f%%</text>`,
			L, W-R, f(y(p)), f(y(p)), L-6, f(y(p)+3.5), p)
	}
	fmt.Fprintf(&b, `<line class="ax" x1="%.0f" x2="%.0f" y1="%s" y2="%s"/>`, L, W-R, f(y(0)), f(y(0)))
	for i := 0; float64(i)*step <= xmax+1e-9; i++ {
		m := float64(i) * step
		anchor, unit := "middle", ""
		if i == 0 {
			anchor = "start"
		}
		if m+step > xmax+1e-9 {
			anchor, unit = "end", " min"
		}
		fmt.Fprintf(&b, `<text x="%s" y="%.0f" text-anchor="%s">%s%s</text>`, f(x(m)), H-6, anchor, strconv.FormatFloat(m, 'f', -1, 64), unit)
	}
	if target > 0 {
		anchor := "middle"
		if at := target / xmax; at > 0.8 {
			anchor = "end"
		} else if at < 0.2 {
			anchor = "start"
		}
		fmt.Fprintf(&b, `<line class="tg" x1="%s" x2="%s" y1="%.0f" y2="%s"/><text class="tl" x="%s" y="%.0f" text-anchor="%s">Target %s min</text>`,
			f(x(target)), f(x(target)), T-6, f(y(0)), f(x(target)), T-10, anchor, strconv.FormatFloat(target, 'f', -1, 64))
	}
	// The judged run is drawn last, on top.
	for i := len(ss) - 1; i >= 0; i-- {
		s := ss[i]
		if s.ev.Cars == 0 {
			continue // nobody leaves by elevator: the legend says so
		}
		pts := []string{f(x(0)) + "," + f(y(0))}
		lastP := 0.0
		for k, m := range s.ev.Curve {
			if !s.ev.Complete && m >= s.ev.Minutes100 {
				// Never reached: flat after the last share it did reach.
				pts = append(pts, f(x(xmax))+","+f(y(lastP)))
				break
			}
			lastP = float64(5 * (k + 1))
			pts = append(pts, f(x(m))+","+f(y(lastP)))
		}
		fmt.Fprintf(&b, `<g class="%s"><polyline points="%s"/>`, s.class, strings.Join(pts, " "))
		if s.ev.Complete {
			marks := []int{100}
			if i == 0 {
				marks = []int{50, 90, 100}
			}
			for _, p := range marks {
				fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="4"/>`, f(x(s.ev.Curve[p/5-1])), f(y(float64(p))))
			}
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</svg></div>`)
	return template.HTML(b.String())
}
