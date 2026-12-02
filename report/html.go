package report

import (
	"embed"
	"html/template"
	"io"
	"strconv"
	"strings"

	"elevatorsim/design"
	"elevatorsim/study"
)

// The printed documents: the report, the comparison and the style they
// share (common.tmpl).
//
//go:embed *.tmpl
var templateFS embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{
	"pct":        func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
	"min":        func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
	"s":          func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
	"itemStatus": itemStatus,
	"upper":      strings.ToUpper,
	"verdictLabel": func(st string) string {
		return map[string]string{NotReady: "Not ready", Incomplete: "Questions open", Ready: "Ready for review"}[st]
	},
	"statusLabel": func(st string) string {
		return map[string]string{
			"pass": "Pass", "fail": "Fail", "warn": "Warn", "needs-input": "Input", "not-applicable": "N/A",
		}[st]
	},
}).ParseFS(templateFS, "*.tmpl"))

// htmlData is what the template sees: the report plus unit-converted
// strings, so the template stays free of unit logic.
type htmlData struct {
	Report
	System      string
	Floor       string // floor height with unit
	Top         string // top floor height with unit
	Load        string // single group
	Speed       string // single group
	D           design.ZoneCandidate
	Sim         ZoneSimulation
	Zones       []htmlZone // zoned buildings
	Evacuations []namedEvac
}

// htmlZone is one row of a zoned building's tables.
type htmlZone struct {
	design.ZoneCandidate
	Sim       ZoneSimulation
	OneCarOut study.OneCarOut
	Evac      study.Evacuation
	First     int
	Load      string
	Speed     string
	Express   string // express run, or "" for the lowest zone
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
	b := r.Project.Building
	data := htmlData{
		Report:      r,
		System:      system,
		Floor:       f(b.FloorHeight, "m", 2),
		Top:         f(float64(b.Floors-1)*b.FloorHeight, "m", 1),
		Evacuations: evacuations(r.Safety),
	}
	if len(r.Design.Zones) > 0 {
		data.D = r.Design.Zones[0]
		data.Load = f(float64(data.D.RatedLoadKg), "kg", 0)
		data.Speed = f(data.D.Speed, "m/s", 2)
	}
	if len(r.Simulation.Zones) > 0 {
		data.Sim = r.Simulation.Zones[0]
	}
	if r.Design.Zoned() {
		for i, z := range r.Design.Zones {
			hz := htmlZone{ZoneCandidate: z, First: max(2, z.LowestServed),
				Load: f(float64(z.RatedLoadKg), "kg", 0), Speed: f(z.Speed, "m/s", 2)}
			if i < len(r.Simulation.Zones) {
				hz.Sim = r.Simulation.Zones[i]
			}
			if i < len(r.Safety.Zones) {
				hz.OneCarOut, hz.Evac = r.Safety.Zones[i].OneCarOut, r.Safety.Zones[i].Evacuation
			}
			if e := z.ExpressFloors(); e > 0 {
				hz.Express = f(float64(e)*z.FloorHeight, "m", 1)
			}
			data.Zones = append(data.Zones, hz)
		}
	}
	return templates.ExecuteTemplate(w, "report.html.tmpl", data)
}
