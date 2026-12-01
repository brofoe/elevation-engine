package report

import (
	_ "embed"
	"html/template"
	"io"
	"strconv"

	"elevatorsim/compliance"
	"elevatorsim/study"
)

//go:embed report.html.tmpl
var htmlSource string

var htmlTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"pct": func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
	"min": func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
	"s":   func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
	"statusLabel": func(st compliance.Status) string {
		return map[compliance.Status]string{
			compliance.Pass: "Pass", compliance.Fail: "Fail",
			compliance.NeedsInput: "Input", compliance.NotApplicable: "N/A",
		}[st]
	},
}).Parse(htmlSource))

// htmlData is what the template sees: the report plus unit-converted
// strings, so the template stays free of unit logic.
type htmlData struct {
	Report
	System      string
	Floor       string // floor height with unit
	Top         string // top floor height with unit
	Load        string
	Speed       string
	Evacuations []namedEvac
}

type namedEvac struct {
	Name string
	Ev   study.Evacuation
}

// HTML writes the report as a printable page: the browser's Print → Save as
// PDF turns it into the PDF report (ADR-0009). Numbers follow system;
// checklist text stays as written in the rules.
func HTML(w io.Writer, r Report, system string) error {
	if system != Imperial {
		system = Metric
	}
	f := func(v float64, unit string, digits int) string {
		x, u := convert(v, unit, system)
		return strconv.FormatFloat(x, 'f', digitsFor(u, digits), 64) + " " + u
	}
	d := r.Design
	return htmlTemplate.Execute(w, htmlData{
		Report: r,
		System: system,
		Floor:  f(d.FloorHeight, "m", 2),
		Top:    f(float64(d.Floors-1)*d.FloorHeight, "m", 1),
		Load:   f(float64(d.RatedLoadKg), "kg", 0),
		Speed:  f(d.Speed, "m/s", 2),
		Evacuations: []namedEvac{
			{"Upper floors first (judged)", r.Safety.Evacuation},
			{"Collective control (comparison)", r.Safety.EvacuationCollective},
		},
	})
}
