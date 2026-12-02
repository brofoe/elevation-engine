// Package server is the web UI: it serves the embedded single-page app,
// JSON endpoints for sizing, recommendation and the safety/compliance
// assessment, and a WebSocket per browser tab that streams a live
// simulation (ADR-0008). It is the only package besides main that does I/O;
// every number it sends comes from design, study, compliance or the
// simulation's event log, never from UI-side calculation.
package server

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"elevatorsim/compliance"
	"elevatorsim/design"
	"elevatorsim/energy"
	"elevatorsim/report"
	"elevatorsim/scenario"
	"elevatorsim/store"
	"elevatorsim/study"
)

//go:embed static
var staticFiles embed.FS

// Options configure the server.
type Options struct {
	// Assess controls the safety simulations run by /api/assess.
	Assess study.Options
	// Store keeps captured runs as slides (ADR-0017); nil turns slides off.
	Store *store.Store
}

// DefaultOptions match the `check` command.
func DefaultOptions() Options {
	o := study.DefaultOptions()
	o.Seeds, o.Minutes = 10, 30
	return Options{Assess: o}
}

// New returns the HTTP handler for the UI.
func New(o Options) http.Handler {
	s := &server{opts: o, store: o.Store, cache: map[string]simulated{}, firefighters: map[string]study.Evacuation{}, powerLoss: map[string]study.PowerLoss{}}
	mux := http.NewServeMux()
	static, _ := fs.Sub(staticFiles, "static")
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /api/presets", s.presets)
	mux.HandleFunc("GET /api/defaults", s.defaults)
	mux.HandleFunc("GET /api/catalog", s.catalog)
	mux.HandleFunc("POST /api/evaluate", s.evaluate)
	mux.HandleFunc("POST /api/recommend", s.recommend)
	mux.HandleFunc("POST /api/assess", s.assess)
	mux.HandleFunc("POST /api/report", s.report)
	mux.HandleFunc("POST /api/compare", s.compare)
	mux.HandleFunc("GET /api/live", s.live)
	s.routeSlides(mux)
	return mux
}

type server struct {
	opts  Options
	store *store.Store // nil: no slides
	views views        // indexed scans of recently viewed slides

	mu    sync.Mutex
	cache map[string]simulated // by design and targets; see simulate
	// firefighters caches the evacuation with fire service cars in
	// firefighter use, by design and number of cars taken.
	firefighters map[string]study.Evacuation
	// powerLoss caches the power loss scenario by design, targets and cars
	// on standby power (ADR-0026).
	powerLoss map[string]study.PowerLoss
}

// cached returns m's value for key, computing and storing it when missing.
// The computation runs outside the lock; two requests may both compute it.
func cached[T any](s *server, m map[string]T, key []any, compute func() T) T {
	kb, _ := json.Marshal(key)
	k := string(kb)
	s.mu.Lock()
	v, ok := m[k]
	s.mu.Unlock()
	if ok {
		return v
	}
	v = compute()
	s.mu.Lock()
	if len(m) >= maxCached {
		clear(m)
	}
	m[k] = v
	s.mu.Unlock()
	return v
}

// simulated is everything simulated for one design.
type simulated struct {
	safety      study.Safety
	validations []study.Validation // one per zone
}

// maxCached bounds the simulation cache; it is cleared when full.
const maxCached = 64

// simulate returns the safety scenarios and the Monte Carlo validation for
// a design. Both are deterministic and depend only on the design and the
// targets, not on the code, declarations or car size, so they are cached:
// changing a declaration re-checks the checklist instantly.
func (s *server) simulate(plan design.Plan, c design.Criteria) (simulated, error) {
	k, _ := json.Marshal([]any{plan.Results(), c})
	key := string(k)
	s.mu.Lock()
	out, ok := s.cache[key]
	s.mu.Unlock()
	if ok {
		return out, nil
	}
	var err error
	if out.safety, err = study.PlanSafety(plan.Results(), c, s.opts.Assess); err != nil {
		return out, err
	}
	if out.validations, err = study.ValidatePlan(plan.Results(), c, s.opts.Assess); err != nil {
		return out, err
	}
	s.mu.Lock()
	if len(s.cache) >= maxCached {
		clear(s.cache)
	}
	s.cache[key] = out
	s.mu.Unlock()
	return out, nil
}

// safetyFor returns the project's safety scenarios: the cached design
// scenarios plus those that depend on the project: the evacuation with its
// fire service cars in firefighter use, the power loss on its standby
// power (both cached), and Phase II in a separate fire service car.
func (s *server) safetyFor(f scenario.File, plan design.Plan, sims simulated) (study.Safety, error) {
	sf, p := sims.safety, f.Compliance
	if k := compliance.FirefighterCars(p, compliance.LargestGroup(plan)); k == 0 {
		compliance.AddFirefighterEvacuation(&sf, p, plan)
	} else {
		sf.FirefighterCars = k
		sf.EvacuationFirefighters = cached(s, s.firefighters, []any{plan.Results(), k}, func() study.Evacuation {
			return study.EvacuatePlanReserving(plan.Results(), k)
		})
	}
	n, assumed := compliance.StandbyCars(p, plan)
	sf.PowerLoss = cached(s, s.powerLoss, []any{plan.Results(), f.Criteria, n}, func() study.PowerLoss {
		return study.PlanPowerLoss(plan.Results(), f.Criteria, s.opts.Assess, n)
	})
	sf.PowerLoss.Assumed = assumed
	return sf, compliance.AddSeparateFireCar(&sf, p, plan)
}

// Catalog is what /api/catalog returns: the code families and, for each,
// the facts the architect can declare, in rule order.
type Catalog struct {
	Codes []CodeInfo `json:"codes"`
}

// CodeInfo is one selectable code family.
type CodeInfo struct {
	ID          string                  `json:"id"`
	Short       string                  `json:"short"` // for the code switch
	Name        string                  `json:"name"`  // editions the rules were written against
	FireService *compliance.FireService `json:"fireService,omitempty"`
	Declarable  []DeclaredFact          `json:"declarable"`
}

// DeclaredFact is one fact the architect can declare.
type DeclaredFact struct {
	Name string `json:"name"`
	compliance.FactInfo
}

func (s *server) catalog(w http.ResponseWriter, r *http.Request) {
	var out Catalog
	for _, code := range compliance.Codes {
		set, err := compliance.Family(code)
		if err != nil {
			writeError(w, err)
			return
		}
		names, _ := compliance.Declarable(code)
		ci := CodeInfo{ID: code, Short: set.Short, Name: set.Name, FireService: set.FireService}
		for _, n := range names {
			ci.Declarable = append(ci.Declarable, DeclaredFact{Name: n, FactInfo: compliance.Catalog[n]})
		}
		out.Codes = append(out.Codes, ci)
	}
	writeJSON(w, out)
}

func (s *server) presets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, design.Presets())
}

// defaults returns a starting project file, so the UI never shows a blank
// form.
func (s *server) defaults(w http.ResponseWriter, r *http.Request) {
	f := scenario.Defaults()
	f.PresetID = "office-20"
	writeJSON(w, f)
}

func (s *server) evaluate(w http.ResponseWriter, r *http.Request) {
	f, ok := readFile(w, r)
	if !ok {
		return
	}
	plan, err := f.Evaluate()
	if err != nil {
		writeError(w, err)
		return
	}
	if f.Compliance.Code == "" {
		f.Compliance.Code = compliance.DefaultCode
	}
	relevant, err := compliance.Relevant(f.Compliance, plan, f.Criteria)
	if err != nil {
		writeError(w, err)
		return
	}
	smallest := plan.Zones[0].RatedLoadKg
	for _, z := range plan.Zones {
		smallest = min(smallest, z.RatedLoadKg)
	}
	opts, err := compliance.Options(f.Compliance, plan)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, Evaluation{Plan: plan, TypicalCar: compliance.TypicalCarSize(smallest), Relevant: relevant, Options: opts})
}

// Evaluation is what /api/evaluate returns: the analytical result for
// every zone, the typical car size the checklist assumes until the
// architect enters one (the smallest zone's), the declarations that
// matter for this building, and the ready-made car options (a stretcher
// car, the code-minimum fire service car).
type Evaluation struct {
	design.Plan
	TypicalCar compliance.CarSize    `json:"typicalCar"`
	Relevant   []string              `json:"relevant"`
	Options    compliance.CarOptions `json:"options"`
}

// Recommendation is what /api/recommend returns: the recommended design
// (zoned only when one group can't serve the building), the best plan for
// each number of zones, and for a single group the best design for each
// car count, to show the trade-offs.
type Recommendation struct {
	Pass        bool               `json:"pass"` // a design meets the targets
	Design      design.Plan        `json:"design"`
	ByZones     []design.Plan      `json:"byZones"`
	PerCarCount []design.Candidate `json:"perCarCount"`
}

func (s *server) recommend(w http.ResponseWriter, r *http.Request) {
	f, ok := readFile(w, r)
	if !ok {
		return
	}
	if f.Criteria.MaxInterval <= 0 || f.Criteria.MinHC5Percent <= 0 {
		writeError(w, errors.New("targets must be positive"))
		return
	}
	// Only cars whose typical size meets the code's accessibility minimums
	// are proposed, so a recommendation never fails the checklist on size.
	space := design.DefaultSearchSpace()
	code := f.Compliance.Code
	if code == "" {
		code = compliance.DefaultCode
	}
	loads, err := compliance.AccessibleLoads(code, space.Loads)
	if err != nil {
		writeError(w, err)
		return
	}
	space.Loads = loads
	rec, err := design.Recommend(f.Inputs(), f.Criteria, space)
	if err != nil {
		writeError(w, err)
		return
	}
	zr, err := design.RecommendZones(f.Inputs(), f.Criteria, space, design.MaxZones)
	if err != nil {
		writeError(w, err)
		return
	}
	out := Recommendation{Pass: zr.Best != nil, ByZones: zr.ByZones}
	switch {
	case zr.Best != nil:
		out.Design = *zr.Best
	case len(zr.ByZones) > 0:
		out.Design = zr.ByZones[len(zr.ByZones)-1] // the most zones tried comes closest
	}
	seen := map[int]bool{}
	for _, c := range rec.Candidates {
		if !seen[c.Cars] {
			seen[c.Cars] = true
			out.PerCarCount = append(out.PerCarCount, c)
		}
	}
	sort.Slice(out.PerCarCount, func(i, j int) bool { return out.PerCarCount[i].Cars < out.PerCarCount[j].Cars })
	writeJSON(w, out)
}

// Assessed is what /api/assess returns: the assessment plus the
// simulation check and the overall verdict, as in the report.
type Assessed struct {
	compliance.Assessment
	Simulation report.Simulation `json:"simulation"`
	Verdict    report.Verdict    `json:"verdict"`
	Energy     energy.Year       `json:"energy"`
}

func (s *server) assess(w http.ResponseWriter, r *http.Request) {
	f, ok := readFile(w, r)
	if !ok {
		return
	}
	rep, a, err := s.buildReport(f)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, Assessed{Assessment: a, Simulation: rep.Simulation, Verdict: rep.Verdict, Energy: rep.Energy})
}

// compare checks two projects (workspaces A and B) and returns them side
// by side (report.Compare). Body: {"a": scenario.File, "b": scenario.File}.
// ?format=csv or html (with units=metric|imperial) gives the comparison as
// a document (ADR-0018); the default is JSON in SI.
func (s *server) compare(w http.ResponseWriter, r *http.Request) {
	var body struct {
		A scenario.File `json:"a"`
		B scenario.File `json:"b"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeError(w, errors.New("could not read the two projects: "+err.Error()))
		return
	}
	var reps [2]report.Report
	var errs [2]error
	var wg sync.WaitGroup
	for i, f := range []scenario.File{body.A, body.B} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reps[i], _, errs[i] = s.buildReport(f)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			writeError(w, fmt.Errorf("design %c: %w", 'A'+i, err))
			return
		}
	}
	c := report.Compare(reps[0], reps[1])
	c.Prepared = time.Now().Format("2006-01-02")
	units := r.URL.Query().Get("units")
	switch r.URL.Query().Get("format") {
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+slug(c.A.Title)+"-vs-"+slug(c.B.Title)+`.csv"`)
		_ = report.CompareCSV(w, c, units)
	case "html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = report.CompareHTML(w, c, units)
	case "", "json":
		writeJSON(w, c)
	default:
		writeError(w, errors.New("format must be json, csv or html"))
	}
}

// report returns the architect report as JSON (SI) or CSV
// (?format=csv&units=metric|imperial), as a download.
func (s *server) report(w http.ResponseWriter, r *http.Request) {
	f, ok := readFile(w, r)
	if !ok {
		return
	}
	rep, _, err := s.buildReport(f)
	if err != nil {
		writeError(w, err)
		return
	}
	rep.Prepared = time.Now().Format("2006-01-02")
	name := slug(rep.Title) + "-report"
	switch r.URL.Query().Get("format") {
	case "xlsx":
		var buf bytes.Buffer
		if err := report.XLSX(&buf, rep, r.URL.Query().Get("units")); err != nil {
			httpError(w, http.StatusInternalServerError, err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.xlsx"`)
		_, _ = w.Write(buf.Bytes())
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
		_ = report.CSV(w, rep, r.URL.Query().Get("units"))
	case "html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = report.HTML(w, rep, r.URL.Query().Get("units"))
	case "", "json":
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	default:
		writeError(w, errors.New("format must be json, csv, xlsx or html"))
	}
}

// buildReport evaluates, simulates (cached) and checks a project.
func (s *server) buildReport(f scenario.File) (report.Report, compliance.Assessment, error) {
	if f.Compliance.Code == "" {
		f.Compliance.Code = compliance.DefaultCode
	}
	if err := f.Compliance.Validate(); err != nil {
		return report.Report{}, compliance.Assessment{}, err
	}
	if err := f.EnergyInputs().Validate(); err != nil {
		return report.Report{}, compliance.Assessment{}, err
	}
	plan, err := f.Evaluate()
	if err != nil {
		return report.Report{}, compliance.Assessment{}, err
	}
	sims, err := s.simulate(plan, f.Criteria)
	if err != nil {
		return report.Report{}, compliance.Assessment{}, err
	}
	sf, err := s.safetyFor(f, plan, sims)
	if err != nil {
		return report.Report{}, compliance.Assessment{}, err
	}
	a, err := compliance.Assess(f.Compliance, plan, f.Criteria, sf)
	if err != nil {
		return report.Report{}, compliance.Assessment{}, err
	}
	return report.Build(f, sims.validations, a), a, nil
}

// slug makes a safe file name from a project name.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if out == "" {
		return "project"
	}
	return out
}

// readFile decodes a project file from the request body.
func readFile(w http.ResponseWriter, r *http.Request) (scenario.File, bool) {
	var f scenario.File
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&f); err != nil {
		writeError(w, errors.New("could not read the project: "+err.Error()))
		return f, false
	}
	return f, true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
