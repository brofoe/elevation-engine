package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/brofoe/elevation-engine/scenario"
	"github.com/brofoe/elevation-engine/slide"
	"github.com/brofoe/elevation-engine/store"
)

// Slides (ADR-0017): a run captured from the live view is stored as an
// immutable scan with an accession number, served as a Deep Zoom image
// (DZI descriptor plus PNG tiles, rendered from the scan on first request
// and cached in the store), probed point by point, and annotated with
// notes. Any Deep Zoom viewer can open /api/slides/{acc}/image/r<n>/slide.dzi
// (the "image" field of GET /api/slides/{acc}).

func (s *server) routeSlides(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/slides", s.slideCreate)
	mux.HandleFunc("GET /api/slides", s.slideList)
	mux.HandleFunc("GET /api/slides/{acc}", s.slideGet)
	mux.HandleFunc("DELETE /api/slides/{acc}", s.slideDelete)
	mux.HandleFunc("GET /api/slides/{acc}/image/{rev}/slide.dzi", s.slideDZI)
	mux.HandleFunc("GET /api/slides/{acc}/image/{rev}/slide_files/{level}/{tile}", s.slideTile)
	mux.HandleFunc("GET /api/slides/{acc}/thumbnail.png", s.slideThumb)
	mux.HandleFunc("GET /api/slides/{acc}/probe", s.slideProbe)
	mux.HandleFunc("GET /api/slides/{acc}/passengers/{id}", s.slidePassenger)
	mux.HandleFunc("GET /api/slides/{acc}/scenario", s.slideScenario)
	mux.HandleFunc("POST /api/slides/{acc}/notes", s.noteCreate)
	mux.HandleFunc("DELETE /api/slides/{acc}/notes/{id}", s.noteDelete)
}

// views caches indexed scans by slide id; a scan is decoded and indexed
// on first use. Scans never change, so entries never go stale.
type views struct {
	mu    sync.Mutex
	byID  map[int64]*slide.View
	order []int64 // least recently used first
}

const maxViews = 6

func (vs *views) get(id int64) *slide.View {
	vs.mu.Lock()
	defer vs.mu.Unlock()
	v := vs.byID[id]
	if v != nil {
		vs.touch(id)
	}
	return v
}

func (vs *views) put(id int64, v *slide.View) {
	vs.mu.Lock()
	defer vs.mu.Unlock()
	if vs.byID == nil {
		vs.byID = map[int64]*slide.View{}
	}
	if _, ok := vs.byID[id]; !ok && len(vs.order) >= maxViews {
		delete(vs.byID, vs.order[0])
		vs.order = vs.order[1:]
	}
	vs.byID[id] = v
	vs.touch(id)
}

func (vs *views) drop(id int64) {
	vs.mu.Lock()
	defer vs.mu.Unlock()
	delete(vs.byID, id)
	vs.touch(id)
	vs.order = vs.order[:len(vs.order)-1]
}

func (vs *views) touch(id int64) {
	for i, x := range vs.order {
		if x == id {
			vs.order = append(vs.order[:i], vs.order[i+1:]...)
			break
		}
	}
	vs.order = append(vs.order, id)
}

var errNoStore = errors.New("the slide store isn't available: start the server with -data <file>")

// slideOf looks up the slide in the path; it writes the error itself.
func (s *server) slideOf(w http.ResponseWriter, r *http.Request) (store.Slide, bool) {
	if s.store == nil {
		httpError(w, http.StatusServiceUnavailable, errNoStore)
		return store.Slide{}, false
	}
	sl, err := s.store.Slide(r.Context(), r.PathValue("acc"))
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, fmt.Errorf("no slide %s", r.PathValue("acc")))
		return sl, false
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return sl, false
	}
	return sl, true
}

// viewOf returns the slide's indexed scan, checking the scan against its
// stored hash the first time.
func (s *server) viewOf(ctx context.Context, sl store.Slide) (*slide.View, error) {
	if v := s.views.get(sl.ID); v != nil {
		return v, nil
	}
	blob, err := s.store.Scan(ctx, sl.ID)
	if err != nil {
		return nil, err
	}
	sc, hash, err := slide.Decode(bytes.NewReader(blob))
	if err != nil {
		return nil, err
	}
	if hash != sl.Hash {
		return nil, fmt.Errorf("slide %s is damaged: its scan doesn't match its hash", sl.Accession)
	}
	v := slide.NewView(sc)
	s.views.put(sl.ID, v)
	return v, nil
}

func httpError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

type captureReq struct {
	Title   string         `json:"title"`
	Ticks   int            `json:"ticks"`
	Project *scenario.File `json:"project"`
}

func (s *server) slideCreate(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		httpError(w, http.StatusServiceUnavailable, errNoStore)
		return
	}
	var req captureReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || req.Project == nil {
		writeError(w, errors.New("could not read the capture request"))
		return
	}
	sc, err := slide.Capture(*req.Project, req.Ticks)
	if err != nil {
		writeError(w, err)
		return
	}
	var gz bytes.Buffer
	hash, err := sc.Encode(&gz)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	f := *req.Project
	f.Run.Actions = sc.Actions // exactly what was replayed
	proj, _ := json.Marshal(f)
	sum, _ := json.Marshal(sc.Summary)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = f.Name
	}
	if title == "" {
		title = "Run"
	}
	if utf8.RuneCountInString(title) > 120 {
		title = string([]rune(title)[:120])
	}
	g := sc.Geometry()
	sl, err := s.store.CreateSlide(r.Context(), store.NewSlide{
		Title: title, Created: time.Now(), Mode: sc.Mode, Floors: sc.Floors, Cars: len(sc.Cars),
		Seconds: float64(sc.Ticks) * sc.TickSeconds, Width: g.Width, Height: g.Height, Hash: hash,
		Summary: sum, Scenario: proj, Scan: gz.Bytes(),
	})
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	s.views.put(sl.ID, slide.NewView(sc))
	w.Header().Set("Location", "/api/slides/"+sl.Accession)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(sl)
}

func (s *server) slideList(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeJSON(w, map[string]any{"available": false, "slides": []store.Slide{}})
		return
	}
	list, err := s.store.Slides(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]any{"available": true, "slides": list})
}

// slideInfo is everything the viewer needs besides tiles: the record, the
// pyramid, the building and cars, the what-ifs and the notes.
type slideInfo struct {
	store.Slide
	Image       string            `json:"image"` // Deep Zoom descriptor URL
	Geometry    slide.Geometry    `json:"geometry"`
	TickSeconds float64           `json:"tickSeconds"`
	FloorHeight float64           `json:"floorHeight"`
	Zones       []string          `json:"zones"`
	Cars        []slide.Car       `json:"cars"`
	Actions     []scenario.Action `json:"actions"`
	RecallTick  int               `json:"recallTick"`
	Summary     scenario.Live     `json:"summary"`
	Passengers  int               `json:"passengers"`
	Legend      slide.Legend      `json:"legend"` // the key, in the tiles' colors (ADR-0020)
	Notes       []store.Note      `json:"notes"`
}

func (s *server) slideGet(w http.ResponseWriter, r *http.Request) {
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	v, err := s.viewOf(r.Context(), sl)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	notes, err := s.store.Notes(r.Context(), sl.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	sc := v.Scan()
	writeJSON(w, slideInfo{Slide: sl, Image: imagePath(sl.Accession), Geometry: v.Geometry(), TickSeconds: sc.TickSeconds, FloorHeight: sc.FloorHeight,
		Zones: sc.Zones, Cars: sc.Cars, Actions: sc.Actions, RecallTick: sc.RecallTick, Summary: sc.Summary,
		Passengers: len(sc.Trips), Legend: v.Legend(), Notes: notes})
}

func (s *server) slideDelete(w http.ResponseWriter, r *http.Request) {
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteSlide(r.Context(), sl.ID); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	s.views.drop(sl.ID)
	w.WriteHeader(http.StatusNoContent)
}

// imagePath is the slide's Deep Zoom descriptor. The renderer version is
// in the path, so a new renderer gets new URLs and no stale cached tiles.
func imagePath(acc string) string {
	return fmt.Sprintf("/api/slides/%s/image/r%d/slide.dzi", acc, slide.RenderVersion)
}

// currentRev checks the path's renderer version; old versions are gone.
func currentRev(w http.ResponseWriter, r *http.Request) bool {
	if r.PathValue("rev") != fmt.Sprintf("r%d", slide.RenderVersion) {
		httpError(w, http.StatusNotFound, errors.New("this slide image version is no longer served: reopen the slide"))
		return false
	}
	return true
}

// immutable marks a response that never changes for this URL: slides are
// never edited and accession numbers are never reused.
func immutable(w http.ResponseWriter, r *http.Request, etag string) bool {
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return true
	}
	return false
}

func (s *server) slideDZI(w http.ResponseWriter, r *http.Request) {
	if !currentRev(w, r) {
		return
	}
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	if immutable(w, r, fmt.Sprintf(`"%s-r%d-dzi"`, sl.Hash[:16], slide.RenderVersion)) {
		return
	}
	v, err := s.viewOf(r.Context(), sl)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/xml")
	_, _ = w.Write([]byte(v.Geometry().DZI()))
}

func (s *server) slideTile(w http.ResponseWriter, r *http.Request) {
	if !currentRev(w, r) {
		return
	}
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	level, err1 := strconv.Atoi(r.PathValue("level"))
	name, isPNG := strings.CutSuffix(r.PathValue("tile"), ".png")
	cs, rs, _ := strings.Cut(name, "_")
	col, err2 := strconv.Atoi(cs)
	row, err3 := strconv.Atoi(rs)
	if err1 != nil || err2 != nil || err3 != nil || !isPNG {
		httpError(w, http.StatusNotFound, errors.New("tiles are <level>/<col>_<row>.png"))
		return
	}
	if immutable(w, r, fmt.Sprintf(`"%s-r%d-%d-%d-%d"`, sl.Hash[:16], slide.RenderVersion, level, col, row)) {
		return
	}
	ctx := r.Context()
	b, cached, err := s.store.Tile(ctx, sl.ID, slide.RenderVersion, level, col, row)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	if !cached {
		v, err := s.viewOf(ctx, sl)
		if err != nil {
			httpError(w, http.StatusInternalServerError, err)
			return
		}
		img, err := v.Tile(level, col, row)
		if err != nil {
			httpError(w, http.StatusNotFound, err)
			return
		}
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
			httpError(w, http.StatusInternalServerError, err)
			return
		}
		b = buf.Bytes()
		_ = s.store.PutTile(ctx, sl.ID, slide.RenderVersion, level, col, row, b) // a cache: a failed write only costs a re-render
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(b)
}

func (s *server) slideThumb(w http.ResponseWriter, r *http.Request) {
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	if immutable(w, r, fmt.Sprintf(`"%s-r%d-thumb"`, sl.Hash[:16], slide.RenderVersion)) {
		return
	}
	v, err := s.viewOf(r.Context(), sl)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_ = png.Encode(w, v.Thumbnail(360, 120))
}

func (s *server) slideProbe(w http.ResponseWriter, r *http.Request) {
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	x, err1 := strconv.ParseFloat(r.URL.Query().Get("x"), 64)
	y, err2 := strconv.ParseFloat(r.URL.Query().Get("y"), 64)
	if err1 != nil || err2 != nil {
		writeError(w, errors.New("probe needs x and y in image pixels"))
		return
	}
	v, err := s.viewOf(r.Context(), sl)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, v.At(x, y))
}

func (s *server) slidePassenger(w http.ResponseWriter, r *http.Request) {
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	v, err := s.viewOf(r.Context(), sl)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	j, found := v.Passenger(id)
	if !found {
		httpError(w, http.StatusNotFound, fmt.Errorf("no passenger %s on %s", r.PathValue("id"), sl.Accession))
		return
	}
	writeJSON(w, j)
}

func (s *server) slideScenario(w http.ResponseWriter, r *http.Request) {
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	b, err := s.store.Scenario(r.Context(), sl.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func (s *server) noteCreate(w http.ResponseWriter, r *http.Request) {
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	var n store.Note
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&n); err != nil {
		writeError(w, errors.New("could not read the note"))
		return
	}
	n.Text = strings.TrimSpace(n.Text)
	if n.Text == "" || utf8.RuneCountInString(n.Text) > 500 {
		writeError(w, errors.New("a note needs 1 to 500 characters"))
		return
	}
	// The image as rendered now: a slide captured under an earlier render
	// version has the height it had then on record (ADR-0020 added panels).
	v, err := s.viewOf(r.Context(), sl)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	if g := v.Geometry(); n.X < 0 || n.Y < 0 || n.X > float64(g.Width) || n.Y > float64(g.Height) {
		writeError(w, errors.New("the note is outside the slide"))
		return
	}
	n.Created = time.Now()
	n, err = s.store.AddNote(r.Context(), sl.ID, n)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(n)
}

func (s *server) noteDelete(w http.ResponseWriter, r *http.Request) {
	sl, ok := s.slideOf(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	err := s.store.DeleteNote(r.Context(), sl.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, fmt.Errorf("no note %d on %s", id, sl.Accession))
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
