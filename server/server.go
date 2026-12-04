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
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/docs"
	"github.com/brofoe/elevation-engine/energy"
	"github.com/brofoe/elevation-engine/report"
	"github.com/brofoe/elevation-engine/scenario"
	"github.com/brofoe/elevation-engine/store"
	"github.com/brofoe/elevation-engine/study"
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
	s := &server{opts: o, store: o.Store, validations: map[string]validated{}, safety: map[string]safetyResult{}}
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
	mux.HandleFunc("GET /api/assumptions", assumptions)
	mux.HandleFunc("GET /api/live", s.live)
	s.routeSlides(mux)
	return mux
}

type server struct {
	opts  Options
	store *store.Store // nil: no slides
	views views        // indexed scans of recently viewed slides

	mu sync.Mutex
	// validations caches the Monte Carlo validation by design and targets,
	// and safety the safety scenarios by design, targets and fire; see
	// simulate.
	validations map[string]validated
	safety      map[string]safetyResult
}

// validated and safetyResult are cached results with their error.
type (
	validated struct {
		v   []study.Validation
		err error
	}
	safetyResult struct {
		s   study.Safety
		err error
	}
)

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

// maxCached bounds the simulation caches; each is cleared when full.
const maxCached = 64

// simulate returns the Monte Carlo validation and the project's safety
// scenarios. Both are deterministic. The validation depends only on the
// design and the targets; the safety scenarios also on the fire (its floor
// and the fire service cars firefighters take, ADR-0027). Neither depends
// on the declarations or the car size, and the power loss holds every
// standby supply, so changing a declaration re-checks instantly.
func (s *server) simulate(f scenario.File, plan design.Plan) (simulated, error) {
	zones, c := plan.Results(), f.Criteria
	fire := compliance.FireFor(f.Compliance, plan)
	v := cached(s, s.validations, []any{zones, c}, func() validated {
		v, err := study.ValidatePlan(zones, c, s.opts.Assess)
		return validated{v, err}
	})
	if v.err != nil {
		return simulated{}, v.err
	}
	sf := cached(s, s.safety, []any{zones, c, fire}, func() safetyResult {
		sf, err := study.PlanSafety(zones, c, s.opts.Assess, fire)
		return safetyResult{sf, err}
	})
	if sf.err != nil {
		return simulated{}, sf.err
	}
	out := simulated{safety: sf.s, validations: v.v}
	// Cached values are shared: copy what the project changes.
	out.safety.PowerLoss.Options = slices.Clone(out.safety.PowerLoss.Options)
	compliance.SelectStandby(&out.safety, f.Compliance, plan)
	return out, compliance.AddSeparateFireCar(&out.safety, f.Compliance, plan)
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

// assumptions serves the assumptions document as a printable page
// (ADR-0030); it changes only with the binary.
func assumptions(w http.ResponseWriter, r *http.Request) {
	var b bytes.Buffer
	if err := report.AssumptionsHTML(&b, docs.Assumptions); err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b.Bytes())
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
	// FireService is set when the recommended cars can't be the fire
	// service cars the code asks for: the two ways to provide them.
	FireService *FireWays `json:"fireService,omitempty"`
}

// FireWays are the two ways to give a building the fire service cars its
// code asks for when the cars sized for traffic can't be them (ADR-0029):
// separate fire service cars beside the recommended group, or a group of
// stretcher cars large enough to serve as fire service cars themselves,
// sized again for the targets. Group is nil when no such group meets them
// (always when zoned: a zone's cars don't serve every floor).
type FireWays struct {
	Separate FireWay  `json:"separate"`
	Group    *FireWay `json:"group,omitempty"`
}

// FireWay is one way: its design, the separate fire service cars or the
// group's car size, and the hoistways it takes in all.
type FireWay struct {
	Design    design.Plan         `json:"design"`
	FireCar   *compliance.FireCar `json:"fireCar,omitempty"`
	Car       *compliance.CarSize `json:"car,omitempty"`
	Hoistways int                 `json:"hoistways"`
}

// fireWays returns the ways to provide fire service cars for a passing
// plan, or nil if its own cars already meet the code's rules for them.
func fireWays(f scenario.File, code string, plan design.Plan, space design.SearchSpace) (*FireWays, error) {
	p := f.Compliance
	p.Code = code
	fails, loads, err := compliance.GroupFireLoads(p, plan, f.Criteria, space.Loads)
	if err != nil || !fails {
		return nil, err
	}
	fc, err := compliance.FireCarMinimum(code)
	if err != nil {
		return nil, err
	}
	out := &FireWays{Separate: FireWay{Design: plan, FireCar: &fc, Hoistways: plan.Cars + fc.Cars()}}
	if plan.Zoned() || len(loads) == 0 {
		return out, nil
	}
	space.Loads = loads
	zr, err := design.RecommendZones(f.Inputs(), f.Criteria, space, 1)
	if err != nil || zr.Best == nil {
		return out, err
	}
	car, err := compliance.StretcherCar(code, zr.Best.Zones[0].RatedLoadKg)
	if err != nil || car == nil {
		return out, err
	}
	out.Group = &FireWay{Design: *zr.Best, Car: car, Hoistways: zr.Best.Cars}
	return out, nil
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
	if out.Pass {
		if out.FireService, err = fireWays(f, code, out.Design, space); err != nil {
			writeError(w, err)
			return
		}
	}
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
	sims, err := s.simulate(f, plan)
	if err != nil {
		return report.Report{}, compliance.Assessment{}, err
	}
	a, err := compliance.Assess(f.Compliance, plan, f.Criteria, sims.safety)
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
