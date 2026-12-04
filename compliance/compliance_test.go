package compliance

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/study"
)

// TestRuleFilesAreWellFormed loads every file in rules/, the design
// guidance included, and catches mistakes in the rule data: unknown keys,
// facts or operators, duplicate IDs, missing citations or fixes, wording
// that claims certification, and a code family header the Go code can't
// use. A new code family is a new rules file (docs/ADDING-A-CODE.md); this
// test is its first check.
func TestRuleFilesAreWellFormed(t *testing.T) {
	ops := map[string]bool{">": true, ">=": true, "<": true, "<=": true, "==": true, "!=": true}
	entries, err := ruleFiles.ReadDir("rules")
	if err != nil {
		t.Fatal(err)
	}
	if Codes[0] != DefaultCode || len(Codes) != len(entries)-1 {
		t.Errorf("Codes = %v from %d rules files; want the default %s first and every file but the guidance", Codes, len(entries), DefaultCode)
	}
	ids := map[string]string{} // rule id to its file: the checklist merges code and guidance rules
	for _, e := range entries {
		code := strings.TrimSuffix(e.Name(), ".json")
		set, err := readRules(code)
		if err != nil {
			t.Fatal(err)
		}
		if set.Code != code || set.Name == "" || set.Short == "" || len(set.Rules) == 0 {
			t.Errorf("%s: bad header (code %q, name %q, short %q) with %d rules", e.Name(), set.Code, set.Name, set.Short, len(set.Rules))
		}
		if code == guidanceFile {
			if set.FireService != nil || set.CarArea != "" {
				t.Errorf("%s: the design guidance must not set fireService or carArea", e.Name())
			}
		} else {
			if !slices.Contains(Codes, code) {
				t.Errorf("%s: not offered in Codes %v", e.Name(), Codes)
			}
			if fs := set.FireService; fs == nil || fs.Cars < 1 || fs.RatedLoadKg <= 0 || fs.Basis == "" {
				t.Errorf("%s: fireService needs cars, ratedLoadKg and basis: %+v", e.Name(), fs)
			}
			if set.CarArea != CarAreaASME && set.CarArea != CarAreaEN {
				t.Errorf("%s: carArea %q is neither %q nor %q", e.Name(), set.CarArea, CarAreaASME, CarAreaEN)
			}
			if fc, err := FireCarMinimum(code); err != nil {
				t.Errorf("%s: %v", e.Name(), err)
			} else if fc.Size.WidthMm == 0 {
				t.Errorf("%s: no stretcher car of %d kg passes the code's own size rules; raise fireService.ratedLoadKg", e.Name(), fc.RatedLoadKg)
			}
			if _, err := LoadRules(code); err != nil {
				t.Errorf("%s: %v", e.Name(), err)
			}
		}
		for _, r := range set.Rules {
			if f, ok := ids[r.ID]; ok {
				t.Errorf("%s: rule %s already in %s", e.Name(), r.ID, f)
			}
			ids[r.ID] = e.Name()
			if r.Topic == "" || r.Requirement == "" || r.Clause == "" || r.Fix == "" || len(r.Require) == 0 {
				t.Errorf("%s: rule %s is missing topic, requirement, clause, fix or require", code, r.ID)
			}
			for _, text := range []string{r.Requirement, r.Fix, r.Clause} {
				if w := claimWord(text); w != "" {
					t.Errorf("%s: rule %s says %q; the checklist screens, it never certifies", code, r.ID, w)
				}
			}
			for _, id := range r.Remedies {
				if id != RemedyStretcher && id != RemedyFireCar && id != RemedyTypical && id != RemedyStandby {
					t.Errorf("%s: rule %s names unknown remedy %q", code, r.ID, id)
				}
			}
			conds := append(append([]Cond{}, r.When...), r.Require...)
			for _, alt := range r.Or {
				conds = append(conds, alt...)
			}
			for _, c := range conds {
				if _, ok := Catalog[c.Fact]; !ok {
					t.Errorf("%s: rule %s uses unknown fact %q", code, r.ID, c.Fact)
				}
				if _, ok := Catalog[c.ValueFact]; c.ValueFact != "" && !ok {
					t.Errorf("%s: rule %s uses unknown fact %q", code, r.ID, c.ValueFact)
				}
				if !ops[c.Op] {
					t.Errorf("%s: rule %s uses unknown operator %q", code, r.ID, c.Op)
				}
			}
		}
	}
}

// claimWord returns a word in s that would claim certification or
// compliance, or "".
func claimWord(s string) string {
	for _, w := range []string{"certif", "compliant", "complies"} {
		if strings.Contains(strings.ToLower(s), w) {
			return w
		}
	}
	return ""
}

func TestRulesRefuseUnknownKeysAndCodes(t *testing.T) {
	if _, err := parseRules("x", []byte(`{"code": "x", "name": "X", "rules": [{"id": "a", "requre": []}]}`)); err == nil {
		t.Error("a misspelt key loaded; it would drop a condition silently")
	}
	for _, code := range []string{guidanceFile, "nfpa"} {
		if _, err := LoadRules(code); err == nil {
			t.Errorf("LoadRules(%q) loaded", code)
		}
		if err := (Project{Code: code}).Validate(); err == nil {
			t.Errorf("a project under %q validated", code)
		}
	}
}

func TestEvaluateStatuses(t *testing.T) {
	set := RuleSet{Code: "test", Rules: []Rule{
		{ID: "pass", Require: []Cond{{Fact: "ratedLoadKg", Op: ">=", Value: 1000}}},
		{ID: "fail", Require: []Cond{{Fact: "ratedLoadKg", Op: ">=", Value: 1588}}, Fix: "bigger car"},
		{ID: "na", When: []Cond{{Fact: "topFloorHeightM", Op: ">", Value: 128}}, Require: []Cond{{Fact: "ratedLoadKg", Op: ">", Value: 1e6}}},
		{ID: "input", Require: []Cond{{Fact: "standbyPower", Op: "==", Value: 1}}},
		{ID: "any", Any: true, Require: []Cond{{Fact: "extraExitStair", Op: "==", Value: 1}, {Fact: "cars", Op: ">=", Value: 2}}},
		{ID: "fail-beats-missing", Require: []Cond{{Fact: "standbyPower", Op: "==", Value: 1}, {Fact: "cars", Op: ">", Value: 5}}},
	}}
	f := Facts{Values: map[string]float64{"ratedLoadKg": 1250, "topFloorHeightM": 70, "cars": 4}}
	want := map[string]Status{"pass": Pass, "fail": Fail, "na": NotApplicable, "input": NeedsInput, "any": Pass, "fail-beats-missing": Fail}
	cl := Evaluate(set, f)
	for _, it := range cl.Items {
		if it.Status != want[it.ID] {
			t.Errorf("%s: status %s, want %s (%s)", it.ID, it.Status, want[it.ID], it.Detail)
		}
		if it.Verified {
			t.Errorf("%s: marked verified", it.ID)
		}
	}
	if cl.Summary != (Summary{Pass: 2, Fail: 2, NeedsInput: 1, NotApplicable: 1}) {
		t.Errorf("summary %+v", cl.Summary)
	}
	if cl.Items[1].Fix != "bigger car" || cl.Items[3].Fix == "" {
		t.Errorf("fail and needs-input items must carry a fix: %+v", cl.Items)
	}
}

func assessed(t *testing.T, floors int, p Project) map[string]Item {
	t.Helper()
	in := design.DefaultInputs()
	in.Floors, in.Population = floors, 100*floors
	plan, err := design.EvaluatePlan(in, []design.Zone{{Cars: 4, RatedLoadKg: 1250, Speed: 3.5}}, design.OfficeCriteria())
	if err != nil {
		t.Fatal(err)
	}
	a, err := Assess(p, plan, design.OfficeCriteria(), study.Safety{})
	if err != nil {
		t.Fatal(err)
	}
	items := map[string]Item{}
	for _, it := range a.Checklist.Items {
		items[it.ID] = it
	}
	return items
}

// TestKeyVerdicts checks the verdicts most likely to change a design: fire
// service car size in a tall IBC building, the height triggers, and the
// assumed car size being flagged.
func TestKeyVerdicts(t *testing.T) {
	tall := assessed(t, 30, Project{Code: ASME}) // 101.5 m
	if it := tall["ibc-fsae-load"]; it.Status != Fail || it.Fix == "" {
		t.Errorf("1,250 kg fire service car in a 101 m building: %+v", it)
	}
	if it := tall["ibc-stretcher"]; it.Status != Fail || len(it.Assumed) == 0 {
		t.Errorf("stretcher check on an assumed 2,000 x 1,400 car should fail and say so: %+v", it)
	}
	if it := tall["ibc-standby-power"]; it.Status != NeedsInput {
		t.Errorf("undeclared standby power: %+v", it)
	}
	if it := tall["ibc-oee-or-stair"]; it.Status != NotApplicable {
		t.Errorf("101 m building is under the 128 m trigger: %+v", it)
	}

	withCar := assessed(t, 30, Project{Code: ASME, FireServiceCar: &FireCar{RatedLoadKg: 1600, Size: CarSize{1400, 2400, 1100}}})
	for _, id := range []string{"ibc-fsae-load", "ibc-stretcher"} {
		if it := withCar[id]; it.Status != Pass {
			t.Errorf("%s with a 1,600 kg 1,400 x 2,400 fire service car: %+v", id, it)
		}
	}

	// IBC §3007.1 needs two fire service access elevators: one separate
	// car is not enough, two are; four group cars of the right size are.
	if it := withCar["ibc-fsae-count"]; it.Status != Fail {
		t.Errorf("one separate fire service car where two are required: %+v", it)
	}
	two := assessed(t, 30, Project{Code: ASME, FireServiceCar: &FireCar{Count: 2, RatedLoadKg: 1600, Size: CarSize{1400, 2400, 1100}}})
	if it := two["ibc-fsae-count"]; it.Status != Pass {
		t.Errorf("two separate fire service cars: %+v", it)
	}
	if it := tall["ibc-fsae-count"]; it.Status != Pass {
		t.Errorf("four group cars as fire service cars: %+v", it)
	}

	// IBC §3002.4 accepts any car for the stretcher: a deep group car
	// passes even with a small separate fire service car.
	deep := assessed(t, 30, Project{Code: ASME, Car: CarSize{1400, 2400, 1100},
		FireServiceCar: &FireCar{RatedLoadKg: 1600, Size: CarSize{2100, 1600, 1100}}})
	if it := deep["ibc-stretcher"]; it.Status != Pass || len(it.Assumed) != 0 {
		t.Errorf("deep entered group car should satisfy the stretcher rule: %+v", it)
	}

	// IBC §3002.2: four cars may not share one hoistway; three may.
	for n, want := range map[float64]Status{4: Fail, 3: Pass} {
		h := assessed(t, 30, Project{Code: ASME, Declared: map[string]float64{"carsPerHoistway": n}})
		if it := h["ibc-cars-per-hoistway"]; it.Status != want {
			t.Errorf("4 cars, %v in one hoistway: %s (%s)", n, it.Status, it.Detail)
		}
	}

	low := assessed(t, 8, Project{Code: ASME}) // 24.5 m
	if it := low["ibc-fsae-load"]; it.Status != NotApplicable {
		t.Errorf("24.5 m building needs no fire service access elevator: %+v", it)
	}

	en := assessed(t, 60, Project{Code: EN, Declared: map[string]float64{"standbyPower": 1}}) // 206.5 m at 3.5 m/s
	if it := en["en81-72-travel-time"]; it.Status != Fail {
		t.Errorf("206.5 m rise at 3.5 m/s cannot be done in 60 s: %+v", it)
	}
	if it := en["en81-72-power"]; it.Status != Pass {
		t.Errorf("declared standby power: %+v", it)
	}
}

// TestMaxCarArea: the typical sizes assumed for blank inputs must fit their
// own load limits under both codes (or every assumed design would fail),
// an oversized car must fail, and the two codes roughly agree.
func TestMaxCarArea(t *testing.T) {
	for _, load := range []int{630, 800, 1000, 1250, 1600} {
		c := TypicalCarSize(load)
		area := float64(c.WidthMm*c.DepthMm) / 1e6
		for _, code := range Codes {
			if limit := MaxCarAreaM2(code, load); area > limit {
				t.Errorf("%s: typical %d kg car %.2f m² exceeds its limit %.2f m²", code, load, area, limit)
			}
		}
	}
	if MaxCarAreaM2(EN, 1000) >= 2.8 {
		t.Errorf("a 1,000 kg car may not be 2.0 x 1.4 m (2.8 m²) under EN 81-20")
	}
	if a, e := MaxCarAreaM2(ASME, 1600), MaxCarAreaM2(EN, 1600); math.Abs(a-e) > 0.03*e {
		t.Errorf("1,600 kg: ASME %.2f m² vs EN %.2f m² differ by more than 3%%", a, e)
	}
	big := assessed(t, 30, Project{Code: EN, Car: CarSize{2600, 1700, 1100}}) // 4.4 m² for 1,250 kg
	if it := big["en81-20-car-area"]; it.Status != Fail {
		t.Errorf("oversized car: %+v", it)
	}
}

// TestAdvisoryCounting: a failed advisory is reported as a failure but
// counted apart, so it doesn't make the design "not ready".
func TestAdvisoryCounting(t *testing.T) {
	set := RuleSet{Code: "test", Rules: []Rule{
		{ID: "hard", Require: []Cond{{Fact: "cars", Op: ">=", Value: 9}}},
		{ID: "soft", Advisory: true, Require: []Cond{{Fact: "cars", Op: ">=", Value: 9}}},
	}}
	cl := Evaluate(set, Facts{Values: map[string]float64{"cars": 4}})
	if cl.Summary.Fail != 1 || cl.Summary.Advisory != 1 || !cl.Items[1].Advisory || cl.Items[1].Status != Fail {
		t.Errorf("summary %+v, items %+v", cl.Summary, cl.Items)
	}
}

// TestFirefighterCars: firefighters take two group cars under IBC, one
// under EN, none when separate fire service cars exist.
func TestFirefighterCars(t *testing.T) {
	for _, tc := range []struct {
		p    Project
		cars int
		want int
	}{
		{Project{Code: ASME}, 6, 2},
		{Project{Code: ASME}, 1, 1},
		{Project{Code: EN}, 6, 1},
		{Project{Code: ASME, FireServiceCar: &FireCar{RatedLoadKg: 1600}}, 6, 0},
	} {
		if got := FirefighterCars(tc.p, tc.cars); got != tc.want {
			t.Errorf("%+v with %d cars: %d, want %d", tc.p, tc.cars, got, tc.want)
		}
	}
}

func TestProjectValidate(t *testing.T) {
	bad := []Project{
		{Code: "nfpa"},
		{Code: ASME, Declared: map[string]float64{"ratedLoadKg": 2000}}, // measured, not declarable
		{Code: ASME, Declared: map[string]float64{"standbyPower": 2}},
	}
	for _, p := range bad {
		if p.Validate() == nil {
			t.Errorf("%+v accepted", p)
		}
	}
}

// TestAccessibleLoads: the recommender's catalog keeps only cars whose
// typical size meets the code's accessibility minimums.
func TestAccessibleLoads(t *testing.T) {
	all := design.DefaultSearchSpace().Loads
	for code, want := range map[string][]int{ASME: {1250, 1600}, EN: {630, 800, 1000, 1250, 1600}} {
		got, err := AccessibleLoads(code, all)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: %v, want %v", code, got, want)
		}
	}
}

// TestCarOptions checks the one-click cars: the stretcher shape for each
// code and load, the code-minimum fire service car, and that the remedies
// offered on failed items are the ones that fix them.
func TestCarOptions(t *testing.T) {
	for _, tc := range []struct {
		code string
		load int
		want string
	}{
		{ASME, 1600, "&{1400 2400 1100}"},
		{ASME, 1250, "<nil>"}, // a deep 1,250 kg car is narrower than ADA allows
		{EN, 1250, "&{1200 2300 1100}"},
		{EN, 1000, "&{1100 2100 900}"},
	} {
		got, err := StretcherCar(tc.code, tc.load)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got) != tc.want {
			t.Errorf("%s %d kg stretcher car: %v, want %s", tc.code, tc.load, got, tc.want)
		}
	}

	// The code-minimum fire service car clears every fire service car rule
	// in a tall building under both codes.
	for code, ids := range map[string][]string{
		ASME: {"ibc-fsae-load", "ibc-fsae-count", "ibc-fsae-all-floors", "ibc-stretcher", "a17-car-area"},
		EN:   {"en81-72-car-size", "en81-72-door", "en81-72-all-floors", "en-stretcher", "en81-20-car-area"},
	} {
		fc, err := FireCarMinimum(code)
		if err != nil {
			t.Fatal(err)
		}
		items := assessed(t, 30, Project{Code: code, FireServiceCar: &fc, Declared: map[string]float64{"stretcherRequired": 1}})
		for _, id := range ids {
			if it := items[id]; it.Status != Pass {
				t.Errorf("%s with the code-minimum fire service car %+v: %s %s (%s)", code, fc, id, it.Status, it.Detail)
			}
		}
	}

	// Remedies: the 1,250 kg ASME group can't be a stretcher car, so the
	// stretcher failure offers only the separate fire service car; an
	// entered car too narrow for ADA offers the typical car.
	tall := assessed(t, 30, Project{Code: ASME, Car: CarSize{1300, 1400, 900}})
	for id, want := range map[string]string{
		"ibc-fsae-load":   "[fireCar]",
		"ibc-stretcher":   "[fireCar]",
		"a117-car-size":   "[typicalCar]",
		"a117-door-width": "[typicalCar]",
	} {
		if got := fmt.Sprint(tall[id].Remedies); got != want {
			t.Errorf("%s remedies %s, want %s", id, got, want)
		}
	}
	enTall := assessed(t, 30, Project{Code: EN, Declared: map[string]float64{"stretcherRequired": 1}})
	if got := fmt.Sprint(enTall["en-stretcher"].Remedies); got != "[stretcherCar fireCar]" {
		t.Errorf("EN stretcher remedies %s, want both", got)
	}

	// ADA Table 407.4.1 accepts a deep 54 x 80 in car with any door.
	deep := assessed(t, 30, Project{Code: ASME, Car: CarSize{1400, 2400, 1100}})
	if it := deep["a117-car-size"]; it.Status != Pass {
		t.Errorf("1,400 x 2,400 deep car should meet the ADA size: %+v", it)
	}
}

// TestStandbyPowerRules: under IBC, standby power must run both fire
// service cars when they are the group's, but needn't with separate fire
// service cars; the standby evacuation advisory needs the declared cars
// and warns when evacuating on them misses the target.
func TestStandbyPowerRules(t *testing.T) {
	decl := func(n float64) map[string]float64 { return map[string]float64{"standbyCars": n} }
	if it := assessed(t, 30, Project{Code: ASME})["ibc-fsae-standby"]; it.Status != NeedsInput {
		t.Errorf("undeclared standby cars: %v", it.Status)
	}
	if it := assessed(t, 30, Project{Code: ASME, Declared: decl(1)})["ibc-fsae-standby"]; it.Status != Fail {
		t.Errorf("one car on standby power, two fire service cars of the group: %v", it.Status)
	}
	if it := assessed(t, 30, Project{Code: ASME, Declared: decl(2)})["ibc-fsae-standby"]; it.Status != Pass {
		t.Errorf("two cars on standby power: %v", it.Status)
	}
	fc := FireCar{RatedLoadKg: 1600, Count: 2}
	if it := assessed(t, 30, Project{Code: ASME, FireServiceCar: &fc, Declared: decl(1)})["ibc-fsae-standby"]; it.Status != Pass {
		t.Errorf("separate fire service cars, one group car on standby power: %v", it.Status)
	}
	if err := (Project{Code: ASME, Declared: decl(1.5)}).Validate(); err == nil {
		t.Error("1.5 cars on standby power accepted")
	}

	in := design.DefaultInputs()
	in.Floors, in.Population = 20, 1200
	plan, err := design.EvaluatePlan(in, []design.Zone{{Cars: 6, RatedLoadKg: 1250, Speed: 3.5}}, design.OfficeCriteria())
	if err != nil {
		t.Fatal(err)
	}
	o := study.Options{Seeds: 2, FirstSeed: 1, WarmupMinutes: 5, Minutes: 10, DrainMinutes: 10}
	var fix string // of the last item checked
	status := func(p Project) Status {
		s, err := Simulate(p, plan, design.OfficeCriteria(), o)
		if err != nil {
			t.Fatal(err)
		}
		a, err := Assess(p, plan, design.OfficeCriteria(), s)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range a.Checklist.Items {
			if it.ID == "guide-evacuation-standby" {
				fix = it.Fix
				return it.Status
			}
		}
		t.Fatal("no standby evacuation item")
		return ""
	}
	target := func(n float64) Project {
		return Project{Code: ASME, Declared: map[string]float64{"standbyCars": n, "evacuationTargetMin": 30}}
	}
	if got := status(Project{Code: ASME, Declared: map[string]float64{"evacuationTargetMin": 30}}); got != NeedsInput {
		t.Errorf("undeclared standby cars: %v", got)
	}
	// The fix asks only for what the architect can declare, never for a
	// simulated result (docs/FIXES.md).
	if !strings.Contains(fix, "standbyCars") || strings.Contains(fix, "evacuationStandbyMin") {
		t.Errorf("needs-input fix %q", fix)
	}
	if got := status(target(1)); got != Fail { // one car, held for firefighters: nobody leaves by elevator
		t.Errorf("one car on standby power, 30 min target: %v", got)
	}
	if got := status(target(6)); got != Pass { // every car, two held: about 24 min
		t.Errorf("every car on standby power, 30 min target: %v", got)
	}

	// ADR-0027: a missed target fails the design (not advisory), and the
	// one-click remedy declares the fewest standby cars that meet it.
	p := target(2)
	s, err := Simulate(p, plan, design.OfficeCriteria(), o)
	if err != nil {
		t.Fatal(err)
	}
	pl := s.PowerLoss
	if pl.StandbyCars != 2 || pl.Recommended <= 2 || pl.Recommended > 6 || pl.PowerKW <= 0 || pl.Options[pl.Recommended].Evacuation.Minutes100 > 30 {
		t.Fatalf("power loss %+v", pl.StandbyOption)
	}
	a, err := Assess(p, plan, design.OfficeCriteria(), s)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range a.Checklist.Items {
		if it.ID == "guide-evacuation-standby" && (it.Status != Fail || it.Advisory || !slices.Contains(it.Remedies, RemedyStandby)) {
			t.Errorf("two standby cars, both held for firefighters: %+v", it)
		}
	}
	if got := status(target(float64(pl.Recommended))); got != Pass {
		t.Errorf("the recommended %d standby cars: %v", pl.Recommended, got)
	}
}

// TestFireFloor: the fire scenarios use the project's fire floor (else the
// top floor); firefighters ride to the floor below it in two of the
// group's cars under IBC, which the judged evacuation holds back, and none
// with separate fire service cars.
func TestFireFloor(t *testing.T) {
	in := design.DefaultInputs()
	in.Floors, in.Population = 20, 1200
	plan, err := design.EvaluatePlan(in, []design.Zone{{Cars: 6, RatedLoadKg: 1250, Speed: 3.5}}, design.OfficeCriteria())
	if err != nil {
		t.Fatal(err)
	}
	if f := FireFor(Project{Code: ASME}, plan); f.Floor != 20 || f.Cars != 2 {
		t.Errorf("default fire %+v", f)
	}
	o := study.Options{Seeds: 2, FirstSeed: 1, WarmupMinutes: 5, Minutes: 10, DrainMinutes: 10}
	s, err := Simulate(Project{Code: ASME, FireFloor: 12}, plan, design.OfficeCriteria(), o)
	if err != nil {
		t.Fatal(err)
	}
	if ev, fr := s.Evacuation, s.FireRecall; ev.FireFloor != 12 || ev.Held != 2 || ev.Cars != 4 || ev.FireFloorOut <= 0 ||
		fr.StagingFloor != 11 || fr.FireCars != 2 || !fr.PhaseIIComplete {
		t.Errorf("fire on floor 12: evacuation %+v, recall %+v", ev, fr)
	}
	fc := FireCar{RatedLoadKg: 1600, Count: 2}
	s, err = Simulate(Project{Code: ASME, FireFloor: 12, FireServiceCar: &fc}, plan, design.OfficeCriteria(), o)
	if err != nil {
		t.Fatal(err)
	}
	if ev, fr := s.Evacuation, s.FireRecall; ev.Held != 0 || ev.Cars != 6 || !fr.SeparateFireCar || fr.FireCars != 2 || fr.CrewsUp.Mean <= fr.FireCarsReady.Mean {
		t.Errorf("separate fire service cars: evacuation %+v, recall %+v", ev, fr)
	}
	// They run on standby power too, whatever else it runs.
	pl := s.PowerLoss
	if pl.FireCarKW <= pl.PeakKWPerCar || pl.PowerKW != pl.Options[pl.StandbyCars].PowerKW {
		t.Errorf("separate fire service cars on standby power: %.0f kW, a passenger car %.0f kW, selected %.0f kW", pl.FireCarKW, pl.PeakKWPerCar, pl.PowerKW)
	}
	for _, opt := range pl.Options[1:] {
		if math.Abs(opt.PowerKW-pl.FireCarKW-float64(opt.Cars)*pl.PeakKWPerCar) > 0.01 {
			t.Errorf("standby power for %d cars: %.1f kW, want %d × %.1f + %.1f", opt.Cars, opt.PowerKW, opt.Cars, pl.PeakKWPerCar, pl.FireCarKW)
		}
	}
	if f := FireFor(Project{Code: ASME, FireFloor: 25}, plan); f.Floor != 20 {
		t.Errorf("a fire above the top floor (the building was made lower): %+v", f)
	}
	if err := (Project{Code: ASME, FireFloor: 1}).Validate(); err == nil {
		t.Error("a fire on the lobby floor was accepted")
	}
}
