package report

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/design"
)

// The comparison as documents (ADR-0018): a printable page (PDF through
// the browser, like the report) and a CSV, both in the units chosen. The
// numbers are the Comparison's; nothing is recomputed here.

// kindUnit maps a CompareRow kind to the SI unit convert understands and
// the decimals shown.
func kindUnit(kind string) (unit string, digits int) {
	switch kind {
	case "count":
		return "", 0
	case "s":
		return "s", 1
	case "min":
		return "min", 1
	case "pct":
		return "%", 1
	case "length":
		return "m", 0
	case "mass":
		return "kg", 0
	case "speed":
		return "m/s", 2
	case "wh":
		return "Wh", 1
	case "kwh":
		return "kWh", 0
	case "kw":
		return "kW", 0
	case "money":
		return "", 0
	}
	return kind, 1
}

// cmpNum formats a comparison row's value in the chosen system: the
// number and its unit (a money row's currency).
func cmpNum(r CompareRow, v float64, system string) (string, string) {
	unit, digits := kindUnit(r.Kind)
	x, u := convert(v, unit, system)
	if r.Kind == "money" {
		u = r.Unit
	}
	return strconv.FormatFloat(x, 'f', digitsFor(u, digits), 64), u
}

// cmpText is cmpNum for reading: large energies and costs get thousands
// separators.
func cmpText(r CompareRow, v float64, system string) string {
	n, u := cmpNum(r, v, system)
	if r.Kind == "kwh" || r.Kind == "money" {
		n = thousands(v)
	}
	return withUnit(n, u)
}

// withUnit joins a number and its unit for reading: "26.0 s", "12.3%".
func withUnit(n, u string) string {
	switch u {
	case "":
		return n
	case "%":
		return n + "%"
	}
	return n + " " + u
}

// planText describes a design in the chosen units: one line for a single
// group, one per zone otherwise, then any separate fire service cars.
func planText(p design.Plan, fc *compliance.FireCar, system string) []string {
	f := func(v float64, unit string, digits int) string {
		x, u := convert(v, unit, system)
		return withUnit(strconv.FormatFloat(x, 'f', digitsFor(u, digits), 64), u)
	}
	var out []string
	for _, z := range p.Zones {
		line := fmt.Sprintf("%s × %s at %s", plural(z.Cars, "car"), f(float64(z.RatedLoadKg), "kg", 0), f(z.Speed, "m/s", 2))
		if p.Zoned() {
			line = fmt.Sprintf("%s (floors %d–%d): %s", z.Name, max(2, z.LowestServed), z.Floors, line)
		}
		out = append(out, line)
	}
	if n := fc.Cars(); n > 0 {
		out = append(out, fmt.Sprintf("plus %s, %s", plural(n, "separate fire service car"), f(float64(fc.RatedLoadKg), "kg", 0)))
	}
	return out
}

// buildingText is the building in one line, in the chosen units.
func buildingText(s Side, system string) string {
	b := s.Project.Building
	x, u := convert(b.FloorHeight, "m", system)
	return fmt.Sprintf("%d floors at %s, %d people above the lobby", b.Floors, withUnit(strconv.FormatFloat(x, 'f', 2, 64), u), b.Population)
}

// CompareCSV writes the comparison as one table for a spreadsheet: the two
// designs, the bottom line, every measure for A and B with the better one,
// and the checklist items that differ.
func CompareCSV(w io.Writer, c Comparison, system string) error {
	if system != Imperial {
		system = Metric
	}
	cw := csv.NewWriter(w)
	row := func(cells ...string) { _ = cw.Write(cells) }
	row("section", "item", "A", "B", "unit", "better", "note")
	row("Comparison", "Units", system, system, "", "", "JSON exports are always SI")
	row("Comparison", "Design", c.A.Title, c.B.Title, "", "", "")
	row("Comparison", "Building", buildingText(c.A, system), buildingText(c.B, system), "", "", "")
	row("Comparison", "Code family", c.A.CodeName, c.B.CodeName, "", "", "")
	row("Comparison", "Cars", strings.Join(planText(c.A.Design, c.A.Project.Compliance.FireServiceCar, system), "; "),
		strings.Join(planText(c.B.Design, c.B.Project.Compliance.FireServiceCar, system), "; "), "", "", "")
	row("Comparison", "Verdict", c.A.Verdict.Status, c.B.Verdict.Status, "", "", "")
	row("Comparison", "Headline", c.A.Verdict.Headline, c.B.Verdict.Headline, "", "", "")
	for _, s := range c.Summary {
		row("Bottom line", s, "", "", "", "", "")
	}
	for _, r := range c.Rows {
		a, u := cmpNum(r, r.A, system)
		b, _ := cmpNum(r, r.B, system)
		note := r.Note
		// The numbers stay numbers; the note says which is a time limit.
		for _, t := range [][2]string{{"A", r.TextA}, {"B", r.TextB}} {
			if t[1] != "" {
				note = strings.TrimPrefix(note+"; "+t[0]+": "+t[1]+", the value is the time limit", "; ")
			}
		}
		row(r.Group, r.Label, a, b, u, strings.ToUpper(r.Better), note)
	}
	for _, d := range c.Items {
		row("Checklist item that differs", d.Topic+": "+d.Requirement, orDash(d.A), orDash(d.B), "", strings.ToUpper(d.Better), d.ID)
	}
	row("Notes", "A better mark means lower is better for times, cars and problems and higher for capacity; none is given within simulation noise or rounding, or across different buildings.", "", "", "", "", "")
	row("Notes", compliance.Disclaimer, "", "", "", "", "")
	cw.Flush()
	return cw.Error()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// cmpPage is what compare.html.tmpl sees.
type cmpPage struct {
	Comparison
	System     string
	Sides      []cmpSide
	Groups     []cmpGroup
	Disclaimer string
	TB         titleBlock
}

type cmpSide struct {
	Key      string // "a" or "b"
	Title    string
	Building string
	Code     string
	Plan     []string
	Verdict  Verdict
}

type cmpGroup struct {
	Name string
	Rows []cmpCell
}

type cmpCell struct {
	Label, Note, A, B, Better string
}

// CompareHTML writes the comparison as a printable page; the browser's
// Print → Save as PDF makes the PDF.
func CompareHTML(w io.Writer, c Comparison, system string) error {
	if system != Imperial {
		system = Metric
	}
	p := cmpPage{Comparison: c, System: system, Disclaimer: compliance.Disclaimer}
	title := c.A.Title + " against " + c.B.Title
	p.TB = titleBlock{Kind: "DESIGN COMPARISON", Title: "Design comparison: A and B", Footer: footer(title, ""), Cells: []kv{
		{"A", c.A.Title + " (" + or(c.A.DesignRef, "no reference") + ")"},
		{"B", c.B.Title + " (" + or(c.B.DesignRef, "no reference") + ")"},
		{"Code family", shortCode(c.A.CodeName) + map[bool]string{true: "", false: " (A); " + shortCode(c.B.CodeName) + " (B)"}[c.A.CodeName == c.B.CodeName]},
		{"Units", map[string]string{Metric: "Metric (SI)", Imperial: "Imperial (US)"}[system]},
		{"Prepared", or(c.Prepared, "not dated")},
		{"Measures", fmt.Sprintf("%d compared, the better one ticked", len(c.Rows))},
	}}
	for i, s := range []Side{c.A, c.B} {
		p.Sides = append(p.Sides, cmpSide{
			Key: string(rune('a' + i)), Title: s.Title, Building: buildingText(s, system), Code: s.CodeName,
			Plan: planText(s.Design, s.Project.Compliance.FireServiceCar, system), Verdict: s.Verdict,
		})
	}
	for _, r := range c.Rows {
		if len(p.Groups) == 0 || p.Groups[len(p.Groups)-1].Name != r.Group {
			p.Groups = append(p.Groups, cmpGroup{Name: r.Group})
		}
		g := &p.Groups[len(p.Groups)-1]
		a, b := cmpText(r, r.A, system), cmpText(r, r.B, system)
		if r.TextA != "" {
			a = r.TextA
		}
		if r.TextB != "" {
			b = r.TextB
		}
		g.Rows = append(g.Rows, cmpCell{Label: r.Label, Note: r.Note, A: a, B: b, Better: r.Better})
	}
	return templates.ExecuteTemplate(w, "compare.html.tmpl", p)
}
