package report

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/scenario"
	"github.com/brofoe/elevation-engine/study"
)

var update = flag.Bool("update", false, "rewrite golden files")

// testOptions keep the simulations short; the numbers are for locking the
// format, not for design.
var testOptions = study.Options{Seeds: 3, FirstSeed: 1, WarmupMinutes: 3, Minutes: 10, DrainMinutes: 10}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./report -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s changed; run go test ./report -update if intended.\n--- got ---\n%s", name, got)
	}
}

// project is the 20-floor office with a mix of answers: some yes, one no,
// the rest open, and an entered car size.
func project(code string) scenario.File {
	f := scenario.Defaults()
	f.Name = "20-floor office"
	f.Compliance = compliance.Project{
		Code:     code,
		Car:      compliance.CarSize{WidthMm: 2000, DepthMm: 1400, DoorMm: 1100},
		Declared: map[string]float64{"standbyPower": 1, "fireServiceOperation": 1, "accessibleControls": 0, "evacuationTargetMin": 30},
	}
	return f
}

// TestReportGolden locks the architect-facing CSV (both unit systems and
// both code families) and the verdict.
func TestReportGolden(t *testing.T) {
	for _, tc := range []struct {
		code, units, file string
	}{
		{compliance.ASME, Metric, "office20_asme_metric.csv.golden"},
		{compliance.EN, Imperial, "office20_en81_imperial.csv.golden"},
	} {
		r, err := Run(project(tc.code), testOptions)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := CSV(&buf, r, tc.units); err != nil {
			t.Fatal(err)
		}
		golden(t, tc.file, buf.Bytes())
		if tc.code == compliance.ASME {
			b, _ := json.MarshalIndent(r.Verdict, "", "  ")
			golden(t, "office20_asme_verdict.json.golden", append(b, '\n'))
			var page bytes.Buffer
			if err := HTML(&page, r, Metric); err != nil {
				t.Fatal(err)
			}
			golden(t, "office20_asme_metric.html.golden", page.Bytes())
		}
		if r.Verdict.Status != NotReady || r.Verdict.Fails == 0 || r.Verdict.Open == 0 {
			t.Errorf("%s: verdict %s, %d fails, %d open", tc.code, r.Verdict.Status, r.Verdict.Fails, r.Verdict.Open)
		}
	}
}

// TestVerdictStatus covers the three outcomes and that a simulated shortfall
// on a design the formula passes counts as a problem.
func TestVerdictStatus(t *testing.T) {
	crit := design.OfficeCriteria()
	passing := design.Plan{Pass: true, Zones: []design.ZoneCandidate{{Candidate: design.Candidate{Pass: true}}}}
	simOK := study.Validation{Requirement: study.Check{ArrivalsPer5m: 100,
		Interval: study.Stat{Mean: 25}, HC5: study.Stat{Mean: 100}}}
	simShort := simOK
	simShort.Requirement.HC5.Mean = 80
	items := func(st ...compliance.Status) compliance.Checklist {
		var cl compliance.Checklist
		for _, s := range st {
			cl.Items = append(cl.Items, compliance.Item{Topic: "T", Status: s, Needs: []string{"standbyPower"}})
		}
		return cl
	}
	for _, tc := range []struct {
		name string
		v    study.Validation
		cl   compliance.Checklist
		want string
	}{
		{"all pass", simOK, items(compliance.Pass, compliance.NotApplicable), Ready},
		{"open question", simOK, items(compliance.Pass, compliance.NeedsInput), Incomplete},
		{"checklist fail", simOK, items(compliance.Fail, compliance.NeedsInput), NotReady},
		{"simulation short", simShort, items(compliance.Pass), NotReady},
	} {
		a := compliance.Assessment{Design: passing, Criteria: crit, Checklist: tc.cl}
		r := Build(scenario.Defaults(), []study.Validation{tc.v}, a)
		if r.Verdict.Status != tc.want {
			t.Errorf("%s: got %s (%s)", tc.name, r.Verdict.Status, r.Verdict.Headline)
		}
	}
}

// TestSameQuestionOnce: two rules waiting on the same declaration are one
// question to answer, not two.
func TestSameQuestionOnce(t *testing.T) {
	need := func(fact string) compliance.Item {
		return compliance.Item{Topic: "Occupant evacuation", Status: compliance.NeedsInput, Needs: []string{fact}}
	}
	a := compliance.Assessment{
		Design:    design.Plan{Pass: true, Zones: []design.ZoneCandidate{{Candidate: design.Candidate{Pass: true}}}},
		Criteria:  design.OfficeCriteria(),
		Checklist: compliance.Checklist{Items: []compliance.Item{need("evacuationTargetMin"), need("evacuationTargetMin"), need("standbyPower")}},
	}
	v := study.Validation{Requirement: study.Check{ArrivalsPer5m: 100, Interval: study.Stat{Mean: 25}, HC5: study.Stat{Mean: 100}}}
	if r := Build(scenario.Defaults(), []study.Validation{v}, a); r.Verdict.Open != 2 {
		t.Errorf("want 2 questions, got %d: %+v", r.Verdict.Open, r.Verdict.Actions)
	}
}
