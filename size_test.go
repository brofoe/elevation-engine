package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"elevatorsim/design"
)

var update = flag.Bool("update", false, "rewrite golden files with current output")

// TestSizeReportGolden locks the architect-facing sizing report. If a change
// to the method or formatting is intended, review the diff and rerun with
// go test . -run TestSizeReportGolden -update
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
			var buf bytes.Buffer
			printRecommendation(&buf, in, rec)

			path := filepath.Join("testdata", tc.name+".golden")
			if *update {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}
			if !bytes.Equal(buf.Bytes(), want) {
				t.Errorf("output differs from %s; rerun with -update if intended.\n--- got ---\n%s", path, buf.String())
			}
		})
	}
}
