package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/study"
)

// TestCompare checks the side-by-side comparison: a design compared with
// itself shows no winner anywhere, and adding a car and separate fire
// service cars shows what each costs and buys.
func TestCompare(t *testing.T) {
	f := project(compliance.ASME)
	a, err := Run(f, testOptions)
	if err != nil {
		t.Fatal(err)
	}
	same := Compare(a, a)
	if !same.SameBuilding || len(same.Items) != 0 {
		t.Errorf("a design against itself: same building %v, %d item diffs", same.SameBuilding, len(same.Items))
	}
	if js, _ := json.Marshal(same); !strings.Contains(string(js), `"items":[]`) {
		t.Errorf("no differing items must encode as [], not null")
	}
	for _, r := range same.Rows {
		if r.Better != "" {
			t.Errorf("%s: %q better against itself", r.Label, r.Better)
		}
	}
	if !strings.Contains(strings.Join(same.Summary, " "), "the same design") || !strings.Contains(strings.Join(same.Summary, " "), "the same result on every item") {
		t.Errorf("summary against itself: %q", same.Summary)
	}

	g := f
	g.Design.Cars++
	g.Compliance.FireServiceCar = &compliance.FireCar{Count: 2, RatedLoadKg: 1600, Size: compliance.CarSize{WidthMm: 1400, DepthMm: 2400, DoorMm: 1100}}
	b, err := Run(g, testOptions)
	if err != nil {
		t.Fatal(err)
	}
	c := Compare(a, b)
	want := map[string]string{
		"Passenger cars":             "a", // fewer cars
		"Hoistway length, all cars":  "a",
		"Interval":                   "b", // the formula's, listed first
		"5-minute handling capacity": "b",
		"Problems to fix":            "b", // the fire service cars fix the load and stretcher items
	}
	for _, r := range c.Rows {
		if w, ok := want[r.Label]; ok {
			if r.Better != w {
				t.Errorf("%s (%s): A %.4g, B %.4g, better %q, want %q", r.Label, r.Group, r.A, r.B, r.Better, w)
			}
			delete(want, r.Label)
		}
	}
	if len(want) != 0 {
		t.Errorf("rows missing: %v", want)
	}
	if got := c.Summary[0]; got != "B has 1 more passenger car and 2 more separate fire service cars compared with A." {
		t.Errorf("summary: %q", got)
	}
	// A different building gets no "better" marks.
	h := f
	h.Building.Floors = 25
	tall, err := Run(h, testOptions)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range Compare(a, tall).Rows {
		if r.Better != "" {
			t.Errorf("different buildings: %s marked %q", r.Label, r.Better)
		}
	}
	// An evacuation that never finished shows why, not its time limit, and
	// one that finished is better whatever the numbers.
	slow, quick := a, a
	slow.Safety.PowerLoss.Evacuation = study.Evacuation{Cars: 1, Minutes100: 360}
	quick.Safety.PowerLoss.Evacuation = study.Evacuation{Cars: 4, Minutes100: 400, Complete: true}
	for _, r := range Compare(slow, quick).Rows {
		if r.Label == "Evacuation on standby power" && (r.TextA != "not finished in 360 min" || r.TextB != "" || r.Better != "b") {
			t.Errorf("unfinished against finished: A %q, B %q, better %q", r.TextA, r.TextB, r.Better)
		}
	}
	fixed := false
	for _, d := range c.Items {
		if d.ID == "ibc-stretcher" && d.A == "fail" && d.B == "pass" && d.Better == "b" {
			fixed = true
		}
	}
	if !fixed {
		t.Errorf("the stretcher item should be fixed in B: %+v", c.Items)
	}
}

// TestCompareGolden locks the comparison documents (ADR-0018) for the
// customer's example: the 20-floor office with 6 cars against 8 of the same
// size and speed. CSV in metric, the printable page in imperial.
func TestCompareGolden(t *testing.T) {
	f := project(compliance.ASME)
	if f.Design.Cars != 6 {
		t.Fatalf("the default office has %d cars; the golden expects 6", f.Design.Cars)
	}
	g := f
	g.Name = "20-floor office, 8 cars"
	g.Design.Cars = 8
	a, err := Run(f, testOptions)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Run(g, testOptions)
	if err != nil {
		t.Fatal(err)
	}
	c := Compare(a, b)
	var csvOut, page bytes.Buffer
	if err := CompareCSV(&csvOut, c, Metric); err != nil {
		t.Fatal(err)
	}
	golden(t, "office20_6v8_metric.csv.golden", csvOut.Bytes())
	if err := CompareHTML(&page, c, Imperial); err != nil {
		t.Fatal(err)
	}
	golden(t, "office20_6v8_imperial.html.golden", page.Bytes())
	for _, want := range []string{"Not a compliance certification", "2 more passenger cars", "2756 lb at 689 fpm"} {
		if !strings.Contains(strings.ToLower(page.String()), strings.ToLower(want)) && !strings.Contains(csvOut.String(), want) {
			t.Errorf("documents miss %q", want)
		}
	}
}
