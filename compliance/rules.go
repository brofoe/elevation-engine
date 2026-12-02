// Package compliance checks a design against building and elevator code
// rules and produces a checklist an architect can act on: pass, fail,
// needs input or not applicable, each with its clause and a plain-language
// fix (ADR-0007).
//
// Rules are data, not code: each code family is a JSON file in rules/,
// embedded in the binary. A rule compares named facts (measured from the
// design and the safety simulations, or declared by the architect) with
// limits. Every clause reference is UNVERIFIED until checked against the
// standard's text, and the checklist is never a compliance certification.
package compliance

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//go:embed rules/*.json
var ruleFiles embed.FS

// The code families shipped. A code family is data: a rules file in
// rules/ whose header says what the Go code needs to know about it (see
// RuleSet), so adding one needs no Go change (docs/ADDING-A-CODE.md).
const (
	ASME = "asme-ibc" // ASME A17.1 / IBC / ICC A117.1 (North America)
	EN   = "en81"     // EN 81 / ISO 8100 plus national regulations (Europe)
)

// DefaultCode is the code family a new project is checked against.
const DefaultCode = ASME

// Codes lists the selectable code families: every rules file except the
// design guidance, the default first, then by name.
var Codes = func() []string {
	entries, err := ruleFiles.ReadDir("rules")
	if err != nil {
		panic(err)
	}
	out := []string{DefaultCode}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".json")
		if name != guidanceFile && name != DefaultCode {
			out = append(out, name)
		}
	}
	return out
}()

// CodeChoices lists the codes in words, e.g. "asme-ibc, en81 or x".
func CodeChoices() string {
	n := len(Codes)
	if n < 2 {
		return strings.Join(Codes, "")
	}
	return strings.Join(Codes[:n-1], ", ") + " or " + Codes[n-1]
}

// guidanceFile holds design-guidance rules applied under every code.
const guidanceFile = "guidance"

// Car-area methods: how a code limits a passenger car's floor area for its
// rated load (MaxCarAreaM2).
const (
	CarAreaASME = "asme-a17.1" // ASME A17.1 §2.16.1.1 formula
	CarAreaEN   = "en81-20"    // EN 81-20 Table 6
)

// RuleSet is one rules file. Its header carries what the code family
// changes outside the rules themselves.
type RuleSet struct {
	Code  string `json:"code"`
	Name  string `json:"name"`  // editions the rules were written against
	Short string `json:"short"` // short name, for the code switch and documents
	// FireService is what the code asks of fire service elevators, for
	// the safety simulations and the one-click fire service cars; nil for
	// the design guidance.
	FireService *FireService `json:"fireService,omitempty"`
	// CarArea is the method limiting car area per rated load: CarAreaASME
	// or CarAreaEN.
	CarArea string `json:"carArea,omitempty"`
	Rules   []Rule `json:"rules"`
}

// FireService is a code's fire service elevators.
type FireService struct {
	// Cars is how many of the group's cars firefighters take when the
	// group's cars are the fire service cars (never more than the group
	// has), and how many separate cars the code minimum proposes.
	Cars int `json:"cars"`
	// RatedLoadKg is the separate fire service car's proposed minimum.
	RatedLoadKg int `json:"ratedLoadKg"`
	// Basis says where the numbers come from, in a few words for the UI,
	// e.g. "two under IBC §3007". UNVERIFIED like every clause.
	Basis string `json:"basis"`
}

// Rule is one checklist item. It applies when every When condition holds;
// it passes when every Require condition holds (or any, if Any is set).
type Rule struct {
	ID          string `json:"id"`
	Topic       string `json:"topic"`
	Requirement string `json:"requirement"` // plain-language statement of the rule
	Clause      string `json:"clause"`      // code references, all UNVERIFIED
	When        []Cond `json:"when,omitempty"`
	Require     []Cond `json:"require"`
	Any         bool   `json:"any,omitempty"`
	// Or lists alternatives: the rule also passes when every condition of
	// one group holds (e.g. the accessible car sizes of ADA Table
	// 407.4.1). Require is the main form, used to describe a failure.
	Or  [][]Cond `json:"or,omitempty"`
	Fix string   `json:"fix"` // what to change when the rule fails
	// Remedies name the one-click changes the UI may offer for a failure
	// (see CarOptions); Assess keeps those that make the rule pass.
	Remedies []string `json:"remedies,omitempty"`
	// Advisory marks good practice the owner may knowingly accept (e.g.
	// degraded service with one car out). A failed advisory is reported but
	// does not make the design "not ready" (ADR-0010).
	Advisory bool `json:"advisory,omitempty"`
}

// Cond compares a fact with a fixed Value, or with another fact when
// ValueFact is set.
type Cond struct {
	Fact      string  `json:"fact"`
	Op        string  `json:"op"` // one of >, >=, <, <=, ==, !=
	Value     float64 `json:"value,omitempty"`
	ValueFact string  `json:"valueFact,omitempty"`
}

// Status is the outcome of one rule.
type Status string

const (
	Pass          Status = "pass"
	Fail          Status = "fail"
	NeedsInput    Status = "needs-input"
	NotApplicable Status = "not-applicable"
)

// Item is one evaluated checklist row.
type Item struct {
	ID          string   `json:"id"`
	Topic       string   `json:"topic"`
	Requirement string   `json:"requirement"`
	Clause      string   `json:"clause"`
	Verified    bool     `json:"verified"` // always false until checked against the standard text
	Status      Status   `json:"status"`
	Detail      string   `json:"detail"`             // what was found, in plain language
	Fix         string   `json:"fix,omitempty"`      // fail: what to change; needs-input: what to declare
	Assumed     []string `json:"assumed,omitempty"`  // facts the result relies on that were assumed, not entered
	Needs       []string `json:"needs,omitempty"`    // needs-input: the unknown facts, by name
	Advisory    bool     `json:"advisory,omitempty"` // good practice, not a requirement; see Rule.Advisory
	Remedies    []string `json:"remedies,omitempty"` // fail: one-click changes that make it pass (CarOptions)
}

// Summary counts items by status. Failed advisories are counted in
// Advisory, not in Fail.
type Summary struct {
	Pass          int `json:"pass"`
	Fail          int `json:"fail"`
	Advisory      int `json:"advisory"`
	NeedsInput    int `json:"needsInput"`
	NotApplicable int `json:"notApplicable"`
}

// Checklist is the result of evaluating one code family.
type Checklist struct {
	Code       string  `json:"code"`
	CodeName   string  `json:"codeName"`
	Summary    Summary `json:"summary"`
	Items      []Item  `json:"items"`
	Disclaimer string  `json:"disclaimer"`
}

// Disclaimer is shown with every checklist.
const Disclaimer = "Screening aid only, not a compliance certification. Clause references and limits are UNVERIFIED " +
	"until checked against the adopted code editions; the authority having jurisdiction and a qualified " +
	"elevator consultant decide compliance."

// Facts are the named values rules read. A fact missing from Values is
// unknown, which makes any rule that needs it "needs input".
type Facts struct {
	Values  map[string]float64 `json:"values"`
	Assumed map[string]bool    `json:"assumed,omitempty"` // defaulted rather than entered
	// Zone names the zone a fact was taken from, in a zoned building where
	// the fact is the worst zone's (ADR-0011).
	Zone map[string]string `json:"zone,omitempty"`
}

// label is a fact's label, naming its zone when it has one.
func (f Facts) label(name string) string {
	if z := f.Zone[name]; z != "" {
		return Catalog[name].Label + " (" + z + " zone)"
	}
	return Catalog[name].Label
}

// LoadRules returns the rules for code, followed by the design-guidance
// rules that apply under every code.
func LoadRules(code string) (RuleSet, error) {
	set, err := Family(code)
	if err != nil {
		return RuleSet{}, err
	}
	g, err := readRules(guidanceFile)
	if err != nil {
		return RuleSet{}, err
	}
	set.Rules = append(set.Rules, g.Rules...)
	return set, nil
}

// Family returns a code family's own rules file (header and rules), without
// the design guidance.
func Family(code string) (RuleSet, error) {
	if !slices.Contains(Codes, code) {
		return RuleSet{}, fmt.Errorf("unknown code %q (choose %s)", code, CodeChoices())
	}
	return readRules(code)
}

var (
	setsMu sync.Mutex
	sets   = map[string]RuleSet{}
)

// readRules parses a rules file once and returns a copy, so callers may
// append to its rules. Unknown fields are an error: a misspelt key would
// otherwise drop a condition silently.
func readRules(name string) (RuleSet, error) {
	setsMu.Lock()
	defer setsMu.Unlock()
	set, ok := sets[name]
	if !ok {
		data, err := ruleFiles.ReadFile("rules/" + name + ".json")
		if err != nil {
			return RuleSet{}, fmt.Errorf("unknown code %q (choose %s)", name, CodeChoices())
		}
		if set, err = parseRules(name, data); err != nil {
			return RuleSet{}, err
		}
		sets[name] = set
	}
	set.Rules = slices.Clone(set.Rules)
	return set, nil
}

// parseRules decodes one rules file, refusing unknown keys.
func parseRules(name string, data []byte) (RuleSet, error) {
	var set RuleSet
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&set); err != nil {
		return RuleSet{}, fmt.Errorf("rules/%s.json: %w", name, err)
	}
	return set, nil
}

// Evaluate runs every rule in set against f.
func Evaluate(set RuleSet, f Facts) Checklist {
	cl := Checklist{Code: set.Code, CodeName: set.Name, Disclaimer: Disclaimer}
	for _, r := range set.Rules {
		it := evalRule(r, f)
		switch it.Status {
		case Pass:
			cl.Summary.Pass++
		case Fail:
			if it.Advisory {
				cl.Summary.Advisory++
			} else {
				cl.Summary.Fail++
			}
		case NeedsInput:
			cl.Summary.NeedsInput++
		case NotApplicable:
			cl.Summary.NotApplicable++
		}
		cl.Items = append(cl.Items, it)
	}
	return cl
}

// condResult is one evaluated condition.
type condResult struct {
	cond    Cond
	known   bool
	ok      bool
	missing []string // unknown facts
}

func evalCond(c Cond, f Facts) condResult {
	res := condResult{cond: c}
	v, ok := f.Values[c.Fact]
	if !ok {
		res.missing = append(res.missing, c.Fact)
	}
	limit := c.Value
	if c.ValueFact != "" {
		lv, ok := f.Values[c.ValueFact]
		if !ok {
			res.missing = append(res.missing, c.ValueFact)
		}
		limit = lv
	}
	if len(res.missing) > 0 {
		return res
	}
	res.known, res.ok = true, compare(v, c.Op, limit)
	return res
}

func compare(v float64, op string, limit float64) bool {
	switch op {
	case ">":
		return v > limit
	case ">=":
		return v >= limit
	case "<":
		return v < limit
	case "<=":
		return v <= limit
	case "==":
		return v == limit
	case "!=":
		return v != limit
	}
	panic("compliance: unknown operator " + op) // rule files are checked by tests
}

func evalRule(r Rule, f Facts) (it Item) {
	it = Item{ID: r.ID, Topic: r.Topic, Requirement: r.Requirement, Clause: r.Clause, Advisory: r.Advisory}
	used := map[string]bool{}
	note := func(c Cond) {
		used[c.Fact] = true
		if c.ValueFact != "" {
			used[c.ValueFact] = true
		}
	}
	defer func() {
		for _, name := range sortedKeys(used) {
			if f.Assumed[name] {
				it.Assumed = append(it.Assumed, Catalog[name].Label)
			}
		}
	}()

	var missing []string
	for _, c := range r.When {
		note(c)
		res := evalCond(c, f)
		if !res.known {
			missing = append(missing, res.missing...)
			continue
		}
		if !res.ok {
			it.Status = NotApplicable
			it.Detail = "Not required: " + describe(res, f, false) + "."
			return it
		}
	}
	if len(missing) > 0 {
		return needsInput(it, missing)
	}

	var passed, failed []condResult
	for _, c := range r.Require {
		note(c)
		res := evalCond(c, f)
		switch {
		case !res.known:
			missing = append(missing, res.missing...)
		case res.ok:
			passed = append(passed, res)
		default:
			failed = append(failed, res)
		}
	}
	if !r.Any && len(failed) > 0 {
		for _, alt := range r.Or {
			var ok []condResult
			for _, c := range alt {
				note(c)
				if res := evalCond(c, f); res.known && res.ok {
					ok = append(ok, res)
				}
			}
			if len(ok) == len(alt) {
				it.Status, it.Detail = Pass, joinDescribe(ok, f, true)
				return it
			}
		}
	}
	switch {
	case r.Any && len(passed) > 0:
		it.Status, it.Detail = Pass, joinDescribe(passed[:1], f, true)
	case !r.Any && len(failed) > 0:
		it.Status, it.Detail, it.Fix = Fail, joinDescribe(failed, f, true), r.Fix
	case len(missing) > 0:
		return needsInput(it, missing)
	case r.Any:
		it.Status, it.Detail, it.Fix = Fail, joinDescribe(failed, f, true), r.Fix
	default:
		it.Status, it.Detail = Pass, joinDescribe(passed, f, true)
	}
	return it
}

func needsInput(it Item, missing []string) Item {
	it.Status = NeedsInput
	var labels, keys []string
	seen := map[string]bool{}
	for _, name := range missing {
		if seen[name] {
			continue
		}
		seen[name] = true
		it.Needs = append(it.Needs, name)
		info := Catalog[name]
		labels = append(labels, info.Label)
		if !info.Declared {
			continue // simulated: it follows from the declarations and the safety check
		}
		hint := "a number"
		if info.Unit != "" {
			hint = "a number in " + info.Unit
		}
		if info.YesNo {
			hint = "yes or no"
		}
		keys = append(keys, fmt.Sprintf("%s (%s)", name, hint))
	}
	it.Detail = "Not known yet: " + strings.Join(labels, "; ") + "."
	if len(keys) > 0 {
		it.Fix = "Declare " + strings.Join(keys, ", ") + "."
	} else {
		it.Fix = "Run the safety check, which simulates it."
	}
	return it
}

func joinDescribe(rs []condResult, f Facts, withLimit bool) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = describe(r, f, withLimit)
	}
	s := strings.Join(parts, "; ")
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// describe states a condition's fact and, for failures and inapplicable
// rules, the limit it was compared with.
func describe(r condResult, f Facts, withLimit bool) string {
	info := Catalog[r.cond.Fact]
	v := f.Values[r.cond.Fact]
	if info.YesNo {
		return fmt.Sprintf("%s: %s", f.label(r.cond.Fact), yesNo(v))
	}
	s := fmt.Sprintf("%s is %s", f.label(r.cond.Fact), withUnit(v, info.Unit))
	limit := r.cond.Value
	if r.cond.ValueFact != "" {
		limit = f.Values[r.cond.ValueFact]
	}
	if withLimit || !r.ok {
		word := map[string]string{">": "more than", ">=": "at least", "<": "less than", "<=": "at most", "==": "exactly", "!=": "not"}[r.cond.Op]
		if r.ok {
			return fmt.Sprintf("%s (%s %s)", s, word, withUnit(limit, info.Unit))
		}
		if withLimit {
			return fmt.Sprintf("%s; needs %s %s", s, word, withUnit(limit, info.Unit))
		}
		return fmt.Sprintf("%s (applies when %s %s)", s, word, withUnit(limit, info.Unit))
	}
	return s
}

func yesNo(v float64) string {
	if v != 0 {
		return "yes"
	}
	return "no"
}

// withUnit formats v with at most one decimal and its unit.
func withUnit(v float64, unit string) string {
	s := strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
	if unit == "" {
		return s
	}
	if one, ok := singular[unit]; ok && s == "1" {
		unit = one
	}
	return s + " " + unit
}

// singular gives the unit for a count of one ("1 car", not "1 cars").
var singular = map[string]string{"cars": "car"}
