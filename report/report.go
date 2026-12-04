// Package report builds the architect report: one document combining the
// analytical design check, the simulation that validates it, the safety
// scenarios and the code checklist, with a single verdict and the list of
// actions that would change it (ADR-0009). JSON keeps SI units; CSV follows
// the metric/imperial choice. No I/O happens here except writing to the
// io.Writer the caller passes.
package report

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/energy"
	"github.com/brofoe/elevation-engine/metrics"
	"github.com/brofoe/elevation-engine/scenario"
	"github.com/brofoe/elevation-engine/study"
)

// Verdict statuses. None of them means "compliant": the report is a
// screening aid, and the checklist is UNVERIFIED.
const (
	NotReady   = "not-ready"  // something fails: fix before going further
	Incomplete = "incomplete" // nothing fails, but questions are open
	Ready      = "ready"      // ready for review by an elevator consultant and the authority
)

// Verdict is the one-line answer and what to do about it.
type Verdict struct {
	Status     string   `json:"status"`
	Headline   string   `json:"headline"`
	Fails      int      `json:"fails"`      // problems to fix
	Open       int      `json:"open"`       // questions to answer
	Advisories int      `json:"advisories"` // good practice not met: fix, or have the owner accept it
	Actions    []Action `json:"actions"`    // fixes first, then questions, then advice
	Basis      []string `json:"basis"`      // what the verdict covers
}

// Action is one thing the architect should do.
type Action struct {
	Kind    string `json:"kind"`    // "fix", "answer" or "advice"
	Area    string `json:"area"`    // capacity, simulation or the checklist topic
	Problem string `json:"problem"` // what is wrong or unknown
	Do      string `json:"do"`      // what to change or declare
	// Remedies are one-click changes that fix a checklist failure
	// (compliance.Item.Remedies), for the UI.
	Remedies []string `json:"remedies,omitempty"`
}

// Report is the combined architect report.
type Report struct {
	Title string `json:"title"`
	// DesignRef identifies the design the report is about: the first 12
	// hex digits of the SHA-256 of the project file (without its live
	// run), so a printed report and its workbook can be matched, and a
	// changed design never shares a reference with the old one.
	DesignRef string `json:"designRef"`
	// Prepared is the date the report was made (YYYY-MM-DD), set by the
	// caller; empty in tests, so the documents stay reproducible.
	Prepared   string        `json:"prepared,omitempty"`
	Project    scenario.File `json:"project"`
	Verdict    Verdict       `json:"verdict"`
	Design     design.Plan   `json:"design"`
	Simulation Simulation    `json:"simulation"`
	Safety     study.Safety  `json:"safety"`
	// Energy is the yearly energy and operating cost estimate (ADR-0025):
	// information for the owner, not part of the verdict.
	Energy     energy.Year          `json:"energy"`
	Checklist  compliance.Checklist `json:"checklist"`
	Facts      compliance.Facts     `json:"facts"`
	Notes      []string             `json:"notes"`
	Disclaimer string               `json:"disclaimer"`
	Options    study.Options        `json:"options"`
}

// Simulation is the Monte Carlo validation of the design, zone by zone,
// without the per-run detail.
type Simulation struct {
	Zones []ZoneSimulation `json:"zones"` // one for a single group
	Pass  bool             `json:"pass"`  // every zone passes
}

// ZoneSimulation is one zone's (or the single group's) validation.
type ZoneSimulation struct {
	Name        string      `json:"name,omitempty"`
	Capacity    study.Check `json:"capacity"`    // arrivals at the design's calculated capacity
	Requirement study.Check `json:"requirement"` // arrivals at the target demand
	// RequirementRuns and CapacityRuns are the checks' per-run results,
	// for the workbook's Runs sheet; left out of the JSON, which carries
	// the statistics.
	RequirementRuns []metrics.Metrics `json:"-"`
	CapacityRuns    []metrics.Metrics `json:"-"`
	IntervalOK      bool              `json:"intervalOk"`
	DeliveredOK     bool              `json:"deliveredOk"`
	Pass            bool              `json:"pass"`
	// Traffic is the zone under each two-way profile (ADR-0024). The
	// design is sized for up-peak, so a profile it can't keep up with is
	// advice, not a failure.
	Traffic []Traffic `json:"traffic"`
}

// Traffic is one zone under one two-way traffic profile.
type Traffic struct {
	Profile     design.Profile    `json:"profile"`
	Mix         string            `json:"mix"` // the trip mix in words
	Check       study.Check       `json:"check"`
	Runs        []metrics.Metrics `json:"-"` // for the workbook's Runs sheet
	DeliveredOK bool              `json:"deliveredOk"`
}

// Notes are the model limits every report states.
var Notes = []string{
	"Sized for the morning up-peak (everyone arriving at the lobby); lunch and mid-day two-way traffic are simulated with assumed mixes (ADR-0024). Collective control dispatch.",
	"Simulated cars hold doors open at least 3 s (car call) or 5 s (hall call); the formulas have no minimum, so they read about 10-13% optimistic.",
	"Evacuation assumes everyone is ready at once, no pre-movement time, unlimited lobby discharge and nobody on the stairs. It is judged fire floor first (the fire floor, the floors above it, then the floors below, nearest first), with the fire service cars held for firefighters from the start; every car and collective control are shown for comparison (ADR-0027).",
	"Phase II assumes firefighters are at the lobby when the fire service cars are recalled and ride them to the floor below the fire; their response time to the building adds to it. After a power failure, standby power supplies the elevators 60 s later (the most IBC Type 60 standby power allows) and lowers cars with the most riders first; riders in a car stopped at a landing count as trapped until it is lowered (ADR-0026). Then the standby cars run a limited service (up-peak formulas). Standby power is each car's peak electrical demand from the energy model; the electrical engineer adds starting current, other loads and margins (ADR-0027).",
	"Car sizes not entered are assumed from ISO 4190-1 typical sizes for the rated load and are marked as assumed.",
	"Energy is an estimate, not a measurement: each simulated trip's drive energy from its motion, load and counterweight, scaled to a year by trips per person and operating days, plus standby power; car masses, efficiency and standby power are typical values (ADR-0025).",
	"Targets are design guidance (CIBSE Guide D), not code requirements.",
}

// ZonedNote is added to Notes for a zoned building.
const ZonedNote = "Zones are separate groups serving the main lobby, sized and simulated independently and combined for the building (evacuation, recall). Lobby crowding, sky lobbies and transfers between zones are not modeled."

// Build combines the parts into a report. a must be the assessment of the
// same design, and vs its validation, one per zone.
func Build(f scenario.File, vs []study.Validation, a compliance.Assessment) Report {
	sim := Simulation{Pass: true}
	for i, v := range vs {
		z := ZoneSimulation{Capacity: stripRuns(v.Capacity), Requirement: stripRuns(v.Requirement),
			RequirementRuns: v.Requirement.Runs, CapacityRuns: v.Capacity.Runs}
		if i < len(a.Design.Zones) {
			z.Name = a.Design.Zones[i].Name
		}
		z.IntervalOK = v.Requirement.IntervalOK(a.Criteria)
		z.DeliveredOK = v.Requirement.DeliveredOK()
		z.Pass = z.IntervalOK && z.DeliveredOK
		sim.Pass = sim.Pass && z.Pass
		z.Traffic = []Traffic{}
		for _, tc := range v.Traffic {
			z.Traffic = append(z.Traffic, Traffic{Profile: tc.Profile, Mix: tc.Profile.Mix(), Check: stripRuns(tc.Check),
				Runs: tc.Check.Runs, DeliveredOK: tc.Check.DeliveredOK()})
		}
		sim.Zones = append(sim.Zones, z)
	}
	notes := Notes
	if a.Design.Zoned() {
		notes = append(append([]string(nil), Notes...), ZonedNote)
	}
	var opts study.Options
	if len(vs) > 0 {
		opts = vs[0].Options
	}

	name := f.Name
	if name == "" {
		name = "Untitled project"
	}
	f.Run = scenario.Run{} // the report covers the design, not an exploratory live run
	r := Report{
		Title:      name,
		DesignRef:  designRef(f),
		Project:    f,
		Design:     a.Design,
		Simulation: sim,
		Safety:     a.Safety,
		Energy:     yearOf(f, a.Design, vs),
		Checklist:  a.Checklist,
		Facts:      a.Facts,
		Notes:      notes,
		Disclaimer: compliance.Disclaimer,
		Options:    opts,
	}
	r.Verdict = verdict(r, a.Criteria)
	return r
}

// yearOf estimates the design's year from each zone's simulated energy per
// passenger trip: up-peak at the target demand and each two-way profile.
func yearOf(f scenario.File, plan design.Plan, vs []study.Validation) energy.Year {
	var zones []energy.Zone
	for i, v := range vs {
		if i >= len(plan.Zones) {
			break
		}
		z := energy.Zone{Name: plan.Zones[i].Name, Cars: plan.Zones[i].Cars, Population: plan.Zones[i].Population,
			PerTrip: map[string]energy.Trip{}}
		trip := func(c study.Check) energy.Trip {
			return energy.Trip{Wh: c.WhPerPassenger.Mean, CI95: c.WhPerPassenger.CI95, ReturnWh: c.ReturnWhPerPassenger.Mean}
		}
		z.PerTrip["upPeak"] = trip(v.Requirement)
		for _, t := range v.Traffic {
			z.PerTrip[t.Profile.ID] = trip(t.Check)
		}
		zones = append(zones, z)
	}
	return energy.Annual(zones, f.Compliance.FireServiceCar.Cars(), f.EnergyInputs(), energy.DefaultModel())
}

// Run computes everything for a project file: evaluation, validation,
// safety scenarios and checklist.
func Run(f scenario.File, o study.Options) (Report, error) {
	plan, err := f.Evaluate()
	if err != nil {
		return Report{}, err
	}
	vs, err := study.ValidatePlan(plan.Results(), f.Criteria, o)
	if err != nil {
		return Report{}, err
	}
	s, err := compliance.Simulate(f.Compliance, plan, f.Criteria, o)
	if err != nil {
		return Report{}, err
	}
	a, err := compliance.Assess(f.Compliance, plan, f.Criteria, s)
	if err != nil {
		return Report{}, err
	}
	return Build(f, vs, a), nil
}

// designRef is the short hash of a project file, grouped for reading:
// "1a2b-3c4d-5e6f".
func designRef(f scenario.File) string {
	b, err := json.Marshal(f)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	h := hex.EncodeToString(sum[:6])
	return h[0:4] + "-" + h[4:8] + "-" + h[8:12]
}

func stripRuns(c study.Check) study.Check {
	c.Runs = nil
	return c
}

func verdict(r Report, c design.Criteria) Verdict {
	var v Verdict
	fix := func(area, problem, do string) {
		v.Actions = append(v.Actions, Action{Kind: "fix", Area: area, Problem: problem, Do: do})
		v.Fails++
	}

	d := r.Design
	for i, f := range d.Failures {
		do := ""
		if i < len(d.Fixes) {
			do = d.Fixes[i]
		}
		fix("Capacity (formula)", capFirst(f)+".", capFirst(do)+".")
	}
	if len(d.Fixes) > len(d.Failures) && len(v.Actions) > 0 { // e.g. "split the building into zones"
		for _, extra := range d.Fixes[len(d.Failures):] {
			v.Actions[len(v.Actions)-1].Do += " " + capFirst(extra) + "."
		}
	}

	if d.Pass { // a failing formula already says what to change
		for _, z := range r.Simulation.Zones {
			req, in := z.Requirement, ""
			if z.Name != "" {
				in = " in the " + strings.ToLower(z.Name) + " zone"
			}
			if !z.IntervalOK {
				fix("Capacity (simulation)",
					fmt.Sprintf("Simulated interval%s %.1f s exceeds the %.0f s target.", in, req.Interval.Mean, c.MaxInterval),
					"Add a car or use faster cars; the formula is optimistic for this design.")
			}
			if !z.DeliveredOK {
				fix("Capacity (simulation)",
					fmt.Sprintf("Simulation%s carries %.0f of the %.0f people arriving per 5 minutes; the lobby queue grows.", in, req.HC5.Mean, req.ArrivalsPer5m),
					"Add a car or use larger cars; the formula is optimistic for this design.")
			}
		}
	}

	var answers, advice []Action
	for _, z := range r.Simulation.Zones {
		in := ""
		if z.Name != "" {
			in = " in the " + strings.ToLower(z.Name) + " zone"
		}
		for _, t := range z.Traffic {
			if !t.DeliveredOK {
				advice = append(advice, Action{Kind: "advice", Area: "Traffic (simulation)",
					Problem: fmt.Sprintf("%s (%s): the simulation%s carries %.0f of the %.0f people arriving per 5 minutes; queues grow.",
						t.Profile.Name, t.Profile.Mix(), in, t.Check.HC5.Mean, t.Check.ArrivalsPer5m),
					Do: "The design is sized for the morning up-peak. If this traffic matters to the owner, add a car or use larger cars."})
			}
		}
	}
	for _, it := range r.Checklist.Items {
		switch {
		case it.Status == compliance.Fail && it.Advisory:
			advice = append(advice, Action{Kind: "advice", Area: it.Topic, Problem: it.Detail, Do: it.Fix})
		case it.Status == compliance.Fail:
			fix(it.Topic, it.Detail, it.Fix)
			v.Actions[len(v.Actions)-1].Remedies = it.Remedies
		case it.Status == compliance.NeedsInput:
			var asks []string
			for _, n := range it.Needs {
				info := compliance.Catalog[n]
				label := info.Short
				if label == "" {
					label = info.Label
				}
				asks = append(asks, label)
			}
			do := "Declare: " + strings.Join(asks, "; ") + "."
			if slices.ContainsFunc(answers, func(a Action) bool { return a.Do == do }) {
				continue // two rules asking the same question are one question
			}
			answers = append(answers, Action{Kind: "answer", Area: it.Topic, Problem: it.Requirement, Do: do})
		}
	}
	v.Open, v.Advisories = len(answers), len(advice)
	v.Actions = append(append(v.Actions, answers...), advice...)

	// Advisories never decide the status; the headline names them so the
	// owner's decision is visible.
	var parts []string
	if v.Fails > 0 {
		parts = append(parts, plural(v.Fails, "problem")+" to fix")
	}
	if v.Open > 0 {
		parts = append(parts, plural(v.Open, "question")+" to answer")
	}
	if v.Advisories > 0 {
		parts = append(parts, plural(v.Advisories, "advisory warning")+" for the owner to accept or fix")
	}
	switch {
	case v.Fails > 0:
		v.Status = NotReady
		v.Headline = "Not ready: " + joinAnd(parts) + "."
	case v.Open > 0:
		v.Status = Incomplete
		v.Headline = "No problems found, but " + joinAnd(parts) + "."
	default:
		v.Status = Ready
		v.Headline = "Ready for review: meets the capacity targets in formula and simulation, and no code item fails or needs input."
		if v.Advisories > 0 {
			v.Headline = "Ready for review, with " + joinAnd(parts) + "."
		}
	}
	if v.Actions == nil {
		v.Actions = []Action{}
	}
	capacity := "Capacity: up-peak formulas (CIBSE Guide D) and Monte Carlo simulation at the target demand."
	if d.Zoned() {
		capacity = fmt.Sprintf("Capacity: up-peak formulas (CIBSE Guide D) and Monte Carlo simulation at the target demand, for each of the %d zones.", len(d.Zones))
	}
	v.Basis = []string{
		capacity,
		"Traffic: lunch peak and mid-day two-way traffic, simulated; a profile the design can't keep up with is advice, since it is sized for up-peak.",
		"Safety: one car out of service, Phase I fire recall and Phase II firefighter service, power loss on standby power (every standby supply), and evacuation by elevator from the fire floor (also on standby power), simulated.",
		"Energy and operating cost: estimated for the owner; not part of the verdict.",
		"Code: " + r.Checklist.CodeName + " (clauses UNVERIFIED).",
	}
	return v
}

// joinAnd joins phrases as "a, b and c".
func joinAnd(parts []string) string {
	if len(parts) <= 1 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
