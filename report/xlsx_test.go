package report

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/brofoe/elevation-engine/compliance"
)

// TestWorkbook checks the .xlsx: a well-formed package whose sheets hold
// the CSV's results as numbers, plus every run, from which the report's
// simulated means can be recomputed. The cells are locked by a golden
// dump, and the bytes are reproducible.
func TestWorkbook(t *testing.T) {
	r, err := Run(project(compliance.ASME), testOptions)
	if err != nil {
		t.Fatal(err)
	}
	var a, b bytes.Buffer
	if err := XLSX(&a, r, Imperial); err != nil {
		t.Fatal(err)
	}
	if err := XLSX(&b, r, Imperial); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("the same report gave two different workbooks")
	}
	zr, err := zip.NewReader(bytes.NewReader(a.Bytes()), int64(a.Len()))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(rc)
		rc.Close()
		parts[f.Name] = string(body)
		d := xml.NewDecoder(bytes.NewReader(body))
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s is not well-formed XML: %v", f.Name, err)
			}
		}
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml", "docProps/core.xml"} {
		if _, ok := parts[name]; !ok {
			t.Errorf("missing part %s", name)
		}
	}
	names := regexp.MustCompile(`<sheet name="([^"]+)"`).FindAllStringSubmatch(parts["xl/workbook.xml"], -1)
	var got []string
	for _, n := range names {
		got = append(got, n[1])
	}
	if want := "Summary,Design,Simulation,Runs,Safety,Evacuation,Energy and cost,Checklist,Actions and notes"; strings.Join(got, ",") != want {
		t.Fatalf("sheets %v, want %s", got, want)
	}

	cells := func(sheet int) map[string]string {
		out := map[string]string{}
		re := regexp.MustCompile(`<c r="([A-Z]+[0-9]+)" s="\d+"(?: t="inlineStr")?>(?:<v>([^<]*)</v>|<is><t xml:space="preserve">([^<]*)</t></is>)</c>`)
		for _, m := range re.FindAllStringSubmatch(parts[fmt.Sprintf("xl/worksheets/sheet%d.xml", sheet)], -1) {
			out[m[1]] = m[2] + m[3]
		}
		return out
	}
	// Numbers are stored as numbers: the floor height in feet.
	design := cells(2)
	found := false
	for k, v := range design {
		if v == "Floor height" {
			row := strings.TrimLeft(k, "AB")
			if x, err := strconv.ParseFloat(design["C"+row], 64); err != nil || math.Abs(x-3.5*3.28084) > 1e-9 {
				t.Errorf("floor height cell %q, want %v ft as a number", design["C"+row], 3.5*3.28084)
			}
			found = true
		}
	}
	if !found {
		t.Error("no floor height row on the Design sheet")
	}
	// The Runs sheet has every seed, and its means are the report's: the
	// interval (column M) at the up-peak target demand, and the travel time
	// (column K) at the lunch peak.
	runs := cells(4)
	mean := func(label, col string) float64 {
		sum, n := 0.0, 0
		for row := headRow + 1; ; row++ {
			zone, ok := runs["A"+strconv.Itoa(row)]
			if !ok {
				break
			}
			if zone != "Whole group" {
				t.Fatalf("row %d zone %q", row, zone)
			}
			if runs["B"+strconv.Itoa(row)] == label {
				x, _ := strconv.ParseFloat(runs[col+strconv.Itoa(row)], 64)
				sum += x
				n++
			}
		}
		if n != testOptions.Seeds {
			t.Fatalf("%d runs %s, want %d", n, label, testOptions.Seeds)
		}
		return sum / float64(n)
	}
	z := r.Simulation.Zones[0]
	if m := mean("up-peak at the target demand", "M"); math.Abs(m-z.Requirement.Interval.Mean) > 1e-6 {
		t.Errorf("runs' mean interval %.6f, report says %.6f", m, z.Requirement.Interval.Mean)
	}
	if m := mean("lunch peak", "K"); math.Abs(m-z.Traffic[0].Check.AvgTravel.Mean) > 1e-6 {
		t.Errorf("runs' mean lunch travel %.6f, report says %.6f", m, z.Traffic[0].Check.AvgTravel.Mean)
	}

	// The Evacuation sheet ends with everyone out: the judged run's time.
	evac := cells(6)
	last := strconv.Itoa(headRow + 21)
	if x, err := strconv.ParseFloat(evac["B"+last], 64); evac["A"+last] != "100" || err != nil || math.Abs(x-r.Safety.Evacuation.Minutes100) > 1e-6 {
		t.Errorf("evacuation sheet row %s: %q %q, want 100%% at %.6f min", last, evac["A"+last], evac["B"+last], r.Safety.Evacuation.Minutes100)
	}

	// A readable dump of the sheets the architect reads (not Runs, which
	// the check above covers), locked as a golden file.
	var dump bytes.Buffer
	for i, name := range got {
		if name == "Runs" {
			continue
		}
		cs := cells(i + 1)
		keys := make([]string, 0, len(cs))
		for k := range cs {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(x, y int) bool { return cellLess(keys[x], keys[y]) })
		fmt.Fprintf(&dump, "== %s\n", name)
		for _, k := range keys {
			fmt.Fprintf(&dump, "%s\t%s\n", k, cs[k])
		}
	}
	golden(t, "office20_asme_imperial.xlsx.golden", dump.Bytes())
}

// cellLess orders cell references by row, then column.
func cellLess(a, b string) bool {
	split := func(s string) (string, int) {
		i := strings.IndexAny(s, "0123456789")
		n, _ := strconv.Atoi(s[i:])
		return s[:i], n
	}
	ca, ra := split(a)
	cb, rb := split(b)
	if ra != rb {
		return ra < rb
	}
	if len(ca) != len(cb) {
		return len(ca) < len(cb)
	}
	return ca < cb
}
