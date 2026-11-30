// Package server is the web UI: it serves the embedded single-page app,
// JSON endpoints for sizing, recommendation and the safety/compliance
// assessment, and a WebSocket per browser tab that streams a live
// simulation (ADR-0008). It is the only package besides main that does I/O;
// every number it sends comes from design, study, compliance or the
// simulation's event log, never from UI-side calculation.
package server

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"sort"

	"elevatorsim/compliance"
	"elevatorsim/design"
	"elevatorsim/scenario"
	"elevatorsim/study"
)

//go:embed static
var staticFiles embed.FS

// Options configure the server.
type Options struct {
	// Assess controls the safety simulations run by /api/assess.
	Assess study.Options
}

// DefaultOptions match the `check` command.
func DefaultOptions() Options {
	o := study.DefaultOptions()
	o.Seeds, o.Minutes = 10, 30
	return Options{Assess: o}
}

// New returns the HTTP handler for the UI.
func New(o Options) http.Handler {
	s := &server{opts: o}
	mux := http.NewServeMux()
	static, _ := fs.Sub(staticFiles, "static")
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /api/presets", s.presets)
	mux.HandleFunc("GET /api/defaults", s.defaults)
	mux.HandleFunc("POST /api/evaluate", s.evaluate)
	mux.HandleFunc("POST /api/recommend", s.recommend)
	mux.HandleFunc("POST /api/assess", s.assess)
	mux.HandleFunc("GET /api/live", s.live)
	return mux
}

type server struct {
	opts Options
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
	cand, err := f.Evaluate()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, cand)
}

// Recommendation is what /api/recommend returns: the chosen design and the
// best design for each car count, to show the trade-off.
type Recommendation struct {
	Pass        bool               `json:"pass"` // a design meets the targets
	Design      design.Candidate   `json:"design"`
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
	rec, err := design.Recommend(f.Inputs(), f.Criteria, design.DefaultSearchSpace())
	if err != nil {
		writeError(w, err)
		return
	}
	out := Recommendation{Pass: rec.Best != nil}
	if rec.Best != nil {
		out.Design = *rec.Best
	} else {
		out.Design = *rec.Closest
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

func (s *server) assess(w http.ResponseWriter, r *http.Request) {
	f, ok := readFile(w, r)
	if !ok {
		return
	}
	if f.Compliance.Code == "" {
		f.Compliance.Code = compliance.ASME
	}
	if err := f.Compliance.Validate(); err != nil {
		writeError(w, err)
		return
	}
	cand, err := f.Evaluate()
	if err != nil {
		writeError(w, err)
		return
	}
	safety, err := study.SafetyScenarios(cand.Result, f.Criteria, s.opts.Assess)
	if err != nil {
		writeError(w, err)
		return
	}
	a, err := compliance.Assess(f.Compliance, cand, f.Criteria, safety)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, a)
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
