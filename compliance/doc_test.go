package compliance

import (
	"bytes"
	"flag"
	"os"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the generated rules section of docs/ASSUMPTIONS.md")

const (
	assumptionsDoc = "../docs/ASSUMPTIONS.md"
	rulesBegin     = "<!-- rules:begin: generated from compliance/rules by `go test ./compliance -update`; do not edit by hand -->\n"
	rulesEnd       = "<!-- rules:end -->"
)

// TestAssumptionsDocListsTheRules keeps the code rules in
// docs/ASSUMPTIONS.md identical to the rules the checklist runs.
func TestAssumptionsDocListsTheRules(t *testing.T) {
	raw, err := os.ReadFile(assumptionsDoc)
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.ReplaceAll(string(raw), "\r\n", "\n")
	i := strings.Index(doc, rulesBegin)
	j := strings.Index(doc, rulesEnd)
	if i < 0 || j < i {
		t.Fatalf("%s has no generated rules section (markers %q and %q)", assumptionsDoc, strings.TrimSpace(rulesBegin), rulesEnd)
	}
	var b bytes.Buffer
	if err := RulesMarkdown(&b); err != nil {
		t.Fatal(err)
	}
	want := doc[:i+len(rulesBegin)] + b.String() + doc[j:]
	if *update {
		if err := os.WriteFile(assumptionsDoc, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if doc != want {
		t.Errorf("the rules in %s differ from compliance/rules; run go test ./compliance -update", assumptionsDoc)
	}
	// Every rule is listed.
	for _, code := range append(append([]string(nil), Codes...), guidanceFile) {
		set, _ := readRules(code)
		for _, r := range set.Rules {
			if !strings.Contains(b.String(), cell(r.Requirement)) {
				t.Errorf("rule %s is missing from the generated table", r.ID)
			}
		}
	}
}
