package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/study"
)

// checkGolden compares got with testdata/name.golden, rewriting it with
// -update.
func checkGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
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
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s; rerun with -update if intended.\n--- got ---\n%s", path, got)
	}
}

// TestValidateReportGolden locks the validation report for a short run.
func TestValidateReportGolden(t *testing.T) {
	in := design.DefaultInputs()
	in.Floors, in.Population = 20, 1200
	rec, err := design.Recommend(in, design.OfficeCriteria(), design.DefaultSearchSpace())
	if err != nil {
		t.Fatal(err)
	}
	o := study.Options{Seeds: 4, FirstSeed: 1, WarmupMinutes: 5, Minutes: 20, DrainMinutes: 20}
	v, err := study.Validate(rec.Best.Result, rec.Criteria, o)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	printValidation(&buf, rec.Best, v)
	checkGolden(t, "validate_20floors_1200", buf.Bytes())
}

var update = flag.Bool("update", false, "rewrite golden files with current output")

// TestSizeReportGolden locks the architect-facing sizing report. If a change
// to the method or formatting is intended, review the diff and rerun with
// go test ./cmd/elevation-engine -run TestSizeReportGolden -update
func TestSizeReportGolden(t *testing.T) {
	for _, tc := range []struct {
		name               string
		floors, population int
	}{
		{"size_20floors_1200", 20, 1200},
		{"size_30floors_2400_needs_zoning", 30, 2400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := design.DefaultInputs()
			in.Floors, in.Population = tc.floors, tc.population
			rec, err := design.Recommend(in, design.OfficeCriteria(), design.DefaultSearchSpace())
			if err != nil {
				t.Fatal(err)
			}
			var zr *design.ZoneRecommendation
			if rec.Best == nil {
				z, err := design.RecommendZones(in, design.OfficeCriteria(), design.DefaultSearchSpace(), design.MaxZones)
				if err != nil {
					t.Fatal(err)
				}
				zr = &z
			}
			var buf bytes.Buffer
			printRecommendation(&buf, in, rec, zr)
			checkGolden(t, tc.name, buf.Bytes())
		})
	}
}
