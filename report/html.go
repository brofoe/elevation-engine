package report

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/study"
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
	"add":        func(a, b float64) float64 { return a + b },
	"n0":         thousands,
	"evacChart":  evacChart,
	"pct0":       func(v float64) string { return strconv.FormatFloat(v*100, 'f', 0, 64) },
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

// titleBlock heads every printed document (common.tmpl): what it is, for
// which design, and that it is a screening aid. Footer is repeated at the
// foot of every printed page.
type titleBlock struct {
	Kind   string
	Title  string
	Cells  []kv
	Footer string
}

type kv struct{ K, V string }

// shortCode is a code family's editions without the note in brackets.
func shortCode(name string) string {
	if i := strings.Index(name, " ("); i > 0 {
		return name[:i]
	}
	return name
}

// footer is the page footer: the document and that it is a screening aid.
func footer(title, ref string) string {
	s := title
	if ref != "" {
		s += " · " + ref
	}
	return s + " · Screening aid, not a compliance certification"
}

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
	Traffic     []htmlTraffic // every zone under every two-way profile
	TB          titleBlock
}

// htmlTraffic is one row of the two-way traffic table.
type htmlTraffic struct {
	Name string // profile, with the zone when zoned
	Mix  string
	Traffic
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
	data.TB = titleBlock{Kind: "ELEVATOR DESIGN REPORT", Title: r.Title, Footer: footer(r.Title, r.DesignRef), Cells: []kv{
		{"Building", fmt.Sprintf("%d floors at %s, %d people above the lobby", b.Floors, data.Floor, b.Population)},
		{"Design", strings.Join(planText(r.Design, r.Project.Compliance.FireServiceCar, system), "; ")},
		{"Code family", shortCode(r.Checklist.CodeName)},
		{"Units", map[string]string{Metric: "Metric (SI)", Imperial: "Imperial (US)"}[system]},
		{"Prepared", or(r.Prepared, "not dated")},
		{"Design reference", or(r.DesignRef, "none")},
	}}
	if len(r.Design.Zones) > 0 {
		data.D = r.Design.Zones[0]
		data.Load = f(float64(data.D.RatedLoadKg), "kg", 0)
		data.Speed = f(data.D.Speed, "m/s", 2)
	}
	if len(r.Simulation.Zones) > 0 {
		data.Sim = r.Simulation.Zones[0]
	}
	for _, z := range r.Simulation.Zones {
		for _, t := range z.Traffic {
			name := t.Profile.Name
			if z.Name != "" {
				name = z.Name + " zone, " + strings.ToLower(name[:1]) + name[1:]
			}
			data.Traffic = append(data.Traffic, htmlTraffic{Name: name, Mix: t.Profile.Mix(), Traffic: t})
		}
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

// thousands rounds v to a whole number with thousands separators:
// 12345.6 is "12,346".
func thousands(v float64) string {
	s := strconv.FormatFloat(math.Abs(math.Round(v)), 'f', 0, 64)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if math.Round(v) < 0 {
		s = "-" + s
	}
	return s
}

// or returns s, or def when s is empty.
func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
