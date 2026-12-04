package server

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/brofoe/elevation-engine/scenario"
	"github.com/brofoe/elevation-engine/slide"
	"github.com/brofoe/elevation-engine/store"
)

func slideServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "slides.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ts := httptest.NewServer(New(Options{Store: st}))
	t.Cleanup(ts.Close)
	return ts
}

func do(t *testing.T, method, url string, hdr map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// TestSlideLifecycle captures a run from a live session, opens it as a Deep
// Zoom image, probes it, pins and removes a note, and deletes it.
func TestSlideLifecycle(t *testing.T) {
	ts := slideServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// The live session hands back the project as it runs, what-ifs included.
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/api/live", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	f := scenario.Defaults()
	for _, m := range []clientMsg{{Type: "pause"}, {Type: "start", Project: &f}, {Type: "pause"},
		{Type: "step"}, {Type: "action", Kind: scenario.Stick, Car: 1}, {Type: "capture"}} {
		if err := wsjson.Write(ctx, conn, m); err != nil {
			t.Fatal(err)
		}
	}
	var cap capture
	for cap.Type != "capture" {
		var raw json.RawMessage
		if err := wsjson.Read(ctx, conn, &raw); err != nil {
			t.Fatal(err)
		}
		_ = json.Unmarshal(raw, &cap)
	}
	if len(cap.Project.Run.Actions) != 1 || cap.Ticks < 1 {
		t.Fatalf("capture %+v", cap)
	}

	// Capture five minutes of that run.
	var sl store.Slide
	if code := post(t, ts, "/api/slides", captureReq{Title: "Office", Ticks: 3000, Project: &cap.Project}, &sl); code != http.StatusCreated {
		t.Fatalf("create: %d %+v", code, sl)
	}
	if !strings.HasPrefix(sl.Accession, "RUN-") || sl.Width != 3001 || sl.Height != 800+slide.PanelGap+240+slide.PanelGap+6*slide.LanePx || len(sl.Hash) != 64 {
		t.Fatalf("slide %+v", sl)
	}
	base := ts.URL + "/api/slides/" + sl.Accession
	img0 := ts.URL + strings.TrimSuffix(imagePath(sl.Accession), "/slide.dzi")

	var info slideInfo
	if err := json.NewDecoder(do(t, "GET", base, nil).Body).Decode(&info); err != nil {
		t.Fatal(err)
	}
	if info.Image != imagePath(sl.Accession) || info.Geometry.MaxLevel != 12 || len(info.Cars) != 6 || len(info.Actions) != 1 || info.Passengers == 0 {
		t.Errorf("info %+v", info)
	}

	// The descriptor is standard Deep Zoom.
	var dzi struct {
		TileSize int `xml:"TileSize,attr"`
		Size     struct {
			Width  int `xml:"Width,attr"`
			Height int `xml:"Height,attr"`
		}
	}
	if err := xml.NewDecoder(do(t, "GET", img0+"/slide.dzi", nil).Body).Decode(&dzi); err != nil {
		t.Fatal(err)
	}
	if dzi.TileSize != 256 || dzi.Size.Width != 3001 || dzi.Size.Height != 1252 {
		t.Errorf("dzi %+v", dzi)
	}
	// Tiles render, are cached, and revalidate with their ETag.
	resp := do(t, "GET", img0+"/slide_files/12/1_2.png", nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("tile: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	img, err := png.Decode(resp.Body)
	if err != nil || img.Bounds().Dx() != 256 {
		t.Fatalf("tile image %v %v", img, err)
	}
	if r := do(t, "GET", img0+"/slide_files/12/1_2.png", map[string]string{"If-None-Match": resp.Header.Get("ETag")}); r.StatusCode != http.StatusNotModified {
		t.Errorf("revalidation: %d", r.StatusCode)
	}
	if r := do(t, "GET", img0+"/slide_files/12/99_0.png", nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("tile past the edge: %d", r.StatusCode)
	}

	// A probe at the lobby finds the lobby.
	var p slide.Probe
	if err := json.NewDecoder(do(t, "GET", base+"/probe?x=1500&y=780", nil).Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Floor != 1 || p.Seconds != 150 {
		t.Errorf("probe %+v", p)
	}

	// Notes.
	var n store.Note
	if code := post(t, ts, "/api/slides/"+sl.Accession+"/notes", store.Note{X: 1500, Y: 780, Text: "lobby queue"}, &n); code != http.StatusCreated {
		t.Fatalf("note: %d", code)
	}
	var bad map[string]string
	if code := post(t, ts, "/api/slides/"+sl.Accession+"/notes", store.Note{X: 1, Y: 1, Text: "  "}, &bad); code != http.StatusBadRequest {
		t.Errorf("empty note: %d", code)
	}
	if r := do(t, "DELETE", base+"/notes/"+jsonNum(n.ID), nil); r.StatusCode != http.StatusNoContent {
		t.Errorf("delete note: %d", r.StatusCode)
	}

	// The stored project replays to the same scan.
	var back scenario.File
	if err := json.NewDecoder(do(t, "GET", base+"/scenario", nil).Body).Decode(&back); err != nil {
		t.Fatal(err)
	}
	sc, err := slide.Capture(back, 3000)
	if err != nil {
		t.Fatal(err)
	}
	if h, _ := sc.Encode(&bytes.Buffer{}); h != sl.Hash {
		t.Error("replaying the stored project gave a different scan")
	}

	if r := do(t, "DELETE", base, nil); r.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", r.StatusCode)
	}
	if r := do(t, "GET", base+"/image/r0/slide.dzi", nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("old renderer version: %d", r.StatusCode)
	}
	if r := do(t, "GET", img0+"/slide.dzi", nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("deleted slide: %d", r.StatusCode)
	}
}

func jsonNum(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// Without a store the app still works; slides say they are unavailable.
func TestSlidesWithoutStore(t *testing.T) {
	ts := testServer(t)
	var list struct {
		Available bool `json:"available"`
	}
	if err := json.NewDecoder(do(t, "GET", ts.URL+"/api/slides", nil).Body).Decode(&list); err != nil || list.Available {
		t.Errorf("list: %+v %v", list, err)
	}
	f := scenario.Defaults()
	var out map[string]string
	if code := post(t, ts, "/api/slides", captureReq{Ticks: 10, Project: &f}, &out); code != http.StatusServiceUnavailable {
		t.Errorf("create without a store: %d", code)
	}
}
