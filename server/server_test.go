package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/report"
	"github.com/brofoe/elevation-engine/scenario"
	"github.com/brofoe/elevation-engine/study"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	o := Options{Assess: study.Options{Seeds: 2, FirstSeed: 1, WarmupMinutes: 3, Minutes: 5, DrainMinutes: 5}}
	ts := httptest.NewServer(New(o))
	t.Cleanup(ts.Close)
	return ts
}

func post(t *testing.T, ts *httptest.Server, path string, body any, out any) int {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(ts.URL+path, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode
}

// TestAPI covers the main path of each endpoint and one bad input.
func TestAPI(t *testing.T) {
	ts := testServer(t)
	f := scenario.Defaults()

	var ev Evaluation
	if code := post(t, ts, "/api/evaluate", f, &ev); code != 200 || len(ev.Zones) != 1 || ev.Zones[0].Interval <= 0 || len(ev.Relevant) == 0 {
		t.Errorf("evaluate: %d %+v", code, ev)
	}
	var rec Recommendation
	if code := post(t, ts, "/api/recommend", f, &rec); code != 200 || !rec.Pass || len(rec.PerCarCount) != design.MaxCarsPerGroup {
		t.Errorf("recommend: %d pass=%v %d rows", code, rec.Pass, len(rec.PerCarCount))
	}
	var a Assessed
	if code := post(t, ts, "/api/assess", f, &a); code != 200 || len(a.Checklist.Items) == 0 || a.Safety.Evacuation.People != 1200 || a.Verdict.Headline == "" {
		t.Errorf("assess: %d, %d items, verdict %q", code, len(a.Checklist.Items), a.Verdict.Headline)
	}

	// Two workspaces compare side by side; a broken one is named.
	g := f
	g.Design.Cars++
	var cmp report.Comparison
	if code := post(t, ts, "/api/compare", map[string]scenario.File{"a": f, "b": g}, &cmp); code != 200 || len(cmp.Rows) == 0 || cmp.B.Design.Cars != f.Design.Cars+1 || !cmp.SameBuilding {
		t.Errorf("compare: %d, %d rows, B has %d cars", code, len(cmp.Rows), cmp.B.Design.Cars)
	}
	brokenB := g
	brokenB.Building.Floors = 1
	var cmpErr map[string]string
	if code := post(t, ts, "/api/compare", map[string]scenario.File{"a": f, "b": brokenB}, &cmpErr); code != 400 || !strings.HasPrefix(cmpErr["error"], "design B:") {
		t.Errorf("compare with a broken B: %d %v", code, cmpErr)
	}

	// The comparison downloads as CSV in the requested units (ADR-0018).
	b, _ := json.Marshal(map[string]scenario.File{"a": f, "b": g})
	resp, err := http.Post(ts.URL+"/api/compare?format=csv&units=imperial", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	cmpCSV := new(bytes.Buffer)
	_, _ = cmpCSV.ReadFrom(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), "-vs-") ||
		!strings.HasPrefix(cmpCSV.String(), "section,item,A,B") || !strings.Contains(cmpCSV.String(), ",ft,") {
		t.Errorf("compare csv: %d %q %.200s", resp.StatusCode, resp.Header.Get("Content-Disposition"), cmpCSV)
	}

	// The report downloads as CSV, in the requested units.
	b, _ = json.Marshal(f)
	resp, err = http.Post(ts.URL+"/api/report?format=csv&units=imperial", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	csvBody := new(bytes.Buffer)
	_, _ = csvBody.ReadFrom(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), ".csv") ||
		!strings.HasPrefix(csvBody.String(), "section,item,value") || !strings.Contains(csvBody.String(), ",fpm,") {
		t.Errorf("report csv: %d %q %.200s", resp.StatusCode, resp.Header.Get("Content-Disposition"), csvBody)
	}

	// The report downloads as an Excel workbook (a zip package).
	resp, err = http.Post(ts.URL+"/api/report?format=xlsx&units=metric", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	xl := new(bytes.Buffer)
	_, _ = xl.ReadFrom(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), ".xlsx") || !strings.HasPrefix(xl.String(), "PK") {
		t.Errorf("report xlsx: %d %q %d bytes", resp.StatusCode, resp.Header.Get("Content-Disposition"), xl.Len())
	}

	// Declarations re-evaluate the checklist (safety results come from the cache).
	var cat Catalog
	resp, err = http.Get(ts.URL + "/api/catalog")
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(resp.Body).Decode(&cat)
	resp.Body.Close()
	if len(cat.Codes) != 2 || len(cat.Codes[0].Declarable) == 0 || cat.Codes[0].Declarable[0].Short == "" {
		t.Fatalf("catalog: %+v", cat)
	}
	status := func(a Assessed, id string) compliance.Status {
		for _, it := range a.Checklist.Items {
			if it.ID == id {
				return it.Status
			}
		}
		t.Fatalf("no item %s", id)
		return ""
	}
	if st := status(a, "ibc-standby-power"); st != compliance.NeedsInput {
		t.Fatalf("undeclared standby power: %s", st)
	}
	for v, want := range map[float64]compliance.Status{1: compliance.Pass, 0: compliance.Fail} {
		g := f
		g.Compliance.Declared = map[string]float64{"standbyPower": v}
		var b Assessed
		if code := post(t, ts, "/api/assess", g, &b); code != 200 || status(b, "ibc-standby-power") != want {
			t.Errorf("standbyPower=%v: %d %s", v, code, status(b, "ibc-standby-power"))
		}
	}

	bad := f
	bad.Building.Floors = 1
	var e map[string]string
	if code := post(t, ts, "/api/evaluate", bad, &e); code != 400 || e["error"] == "" {
		t.Errorf("bad building: %d %v", code, e)
	}

	resp, err = http.Get(ts.URL + "/")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("index: %v %v", err, resp)
	}
	resp.Body.Close()
}

// TestLiveSession drives a small evacuation through the WebSocket: start,
// a what-if action, and frames until the run finishes.
func TestLiveSession(t *testing.T) {
	ts := testServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/api/live", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	f := scenario.Defaults()
	f.Building = scenario.Building{Floors: 8, FloorHeight: 3.5, Population: 120}
	f.Design.Cars = 4 // two of them held for firefighters
	f.Run.Mode = scenario.Evacuation
	send := func(m clientMsg) {
		if err := wsjson.Write(ctx, conn, m); err != nil {
			t.Fatal(err)
		}
	}
	send(clientMsg{Type: "speed", Value: 1000})
	send(clientMsg{Type: "start", Project: &f})
	send(clientMsg{Type: "action", Kind: scenario.OutOfService, Car: 1})

	var sawStarted, sawAction bool
	for {
		var raw map[string]json.RawMessage
		if err := wsjson.Read(ctx, conn, &raw); err != nil {
			t.Fatalf("read: %v (started=%v action=%v)", err, sawStarted, sawAction)
		}
		var kind string
		_ = json.Unmarshal(raw["type"], &kind)
		switch kind {
		case "error":
			t.Fatalf("server error: %s", raw["message"])
		case "started":
			sawStarted = true
		case "frame":
			var fr frame
			b, _ := json.Marshal(raw)
			if err := json.Unmarshal(b, &fr); err != nil {
				t.Fatal(err)
			}
			if fr.Actions != nil && len(*fr.Actions) == 1 && (*fr.Actions)[0].Kind == scenario.OutOfService {
				sawAction = true
			}
			if fr.Finished {
				if !sawStarted || !sawAction || fr.Live == nil || fr.Live.Evacuated != 100 {
					t.Errorf("finished frame: started=%v action=%v live=%+v", sawStarted, sawAction, fr.Live)
				}
				return
			}
		}
	}
}

// TestFireWays (ADR-0029): the 20-floor office's recommended cars can't be
// IBC fire service cars, so Recommend offers both ways, and each passes the
// fire service rules it was offered for: separate cars beside the group,
// or a re-sized group of stretcher cars in fewer hoistways. EN 81's
// typical cars already serve, so nothing is offered there.
func TestFireWays(t *testing.T) {
	ts := testServer(t)
	f := scenario.Defaults()
	f.Compliance.Code = compliance.ASME
	var rec Recommendation
	if code := post(t, ts, "/api/recommend", f, &rec); code != 200 || !rec.Pass || rec.FireService == nil {
		t.Fatalf("recommend: %d pass=%v fireService=%v", code, rec.Pass, rec.FireService)
	}
	sep, grp := rec.FireService.Separate, rec.FireService.Group
	if sep.FireCar == nil || sep.FireCar.Count != 2 || sep.FireCar.RatedLoadKg != 1600 || sep.Hoistways != rec.Design.Cars+2 {
		t.Errorf("separate way: %+v, %d hoistways for %d cars", sep.FireCar, sep.Hoistways, rec.Design.Cars)
	}
	if grp == nil || grp.Car == nil || !grp.Design.Pass || grp.Design.Zones[0].RatedLoadKg < 1600 || grp.Hoistways != grp.Design.Cars || grp.Hoistways >= sep.Hoistways {
		t.Fatalf("group way: %+v", grp)
	}
	set, err := compliance.LoadRules(compliance.ASME)
	if err != nil {
		t.Fatal(err)
	}
	fireFails := func(p compliance.Project, plan design.Plan) []string {
		a, err := compliance.Assess(p, plan, f.Criteria, study.Safety{})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for i, r := range set.Rules {
			if slices.Contains(r.Remedies, compliance.RemedyFireCar) && a.Checklist.Items[i].Status == compliance.Fail {
				out = append(out, r.ID)
			}
		}
		return out
	}
	p := f.Compliance
	if got := fireFails(p, rec.Design); len(got) == 0 {
		t.Error("the recommended cars alone should fail a fire service rule")
	}
	ps := p
	ps.FireServiceCar = sep.FireCar
	if got := fireFails(ps, sep.Design); len(got) > 0 {
		t.Errorf("separate way fails %v", got)
	}
	pg := p
	pg.Car = *grp.Car
	if got := fireFails(pg, grp.Design); len(got) > 0 {
		t.Errorf("group way fails %v", got)
	}

	f.Compliance.Code = compliance.EN
	rec = Recommendation{}
	if code := post(t, ts, "/api/recommend", f, &rec); code != 200 || rec.FireService != nil {
		t.Errorf("EN 81: %d fireService=%+v, want none", code, rec.FireService)
	}
}

// TestZonedBuilding: the supertall preset gets a zoned recommendation that
// meets the targets, and its assessment covers every zone and flags what
// zoning changes in the code: fire service cars that serve every floor,
// and emergency doors in the express hoistways.
func TestZonedBuilding(t *testing.T) {
	ts := testServer(t)
	f := scenario.Defaults()
	for _, p := range design.Presets() {
		if p.ID == "office-supertall-60" {
			f.Building = scenario.Building{Floors: p.Floors, FloorHeight: p.FloorHeight, Population: p.Population}
			f.Criteria = p.Criteria
		}
	}
	var rec Recommendation
	if code := post(t, ts, "/api/recommend", f, &rec); code != 200 || !rec.Pass || !rec.Design.Zoned() || len(rec.ByZones) < 3 || rec.ByZones[0].Pass {
		t.Fatalf("recommend: %d pass=%v zones=%d byZones=%d", code, rec.Pass, len(rec.Design.Zones), len(rec.ByZones))
	}
	if fs := rec.FireService; fs == nil || fs.Group != nil || fs.Separate.Hoistways != rec.Design.Cars+2 {
		t.Errorf("zoned: fire service ways %+v, want separate cars only (zones don't serve every floor)", fs)
	}
	f.Design.Zones = rec.Design.Designs()

	var ev Evaluation
	if code := post(t, ts, "/api/evaluate", f, &ev); code != 200 || !ev.Pass || len(ev.Zones) != len(f.Design.Zones) {
		t.Fatalf("evaluate zoned: %d %+v", code, ev.Plan)
	}
	if fc := ev.Options.FireCar; fc.Count != 2 || fc.RatedLoadKg != 1600 || fc.Size.DepthMm < 2134 {
		t.Errorf("code-minimum fire service car under IBC: %+v", fc)
	}
	relevant := strings.Join(ev.Relevant, ",")
	if !strings.Contains(relevant, "emergencyDoors") || !strings.Contains(relevant, "extraExitStair") {
		t.Errorf("a 236 m zoned tower should be asked about emergency doors and the extra stair: %s", relevant)
	}

	var a Assessed
	if code := post(t, ts, "/api/assess", f, &a); code != 200 || len(a.Safety.Zones) != len(f.Design.Zones) || a.Safety.Evacuation.People != f.Building.Population {
		t.Fatalf("assess zoned: %d, %d zones, %d people", code, len(a.Safety.Zones), a.Safety.Evacuation.People)
	}
	want := map[string]compliance.Status{"ibc-fsae-all-floors": compliance.Fail, "a17-blind-hoistway": compliance.NeedsInput}
	for _, it := range a.Checklist.Items {
		if st, ok := want[it.ID]; ok && it.Status != st {
			t.Errorf("%s: %s, want %s (%s)", it.ID, it.Status, st, it.Detail)
		}
	}

	// The one-click fix offered is the code-minimum fire service car, and
	// applying it (as the UI does) clears the failure.
	for _, it := range a.Checklist.Items {
		if it.ID == "ibc-fsae-all-floors" && strings.Join(it.Remedies, ",") != compliance.RemedyFireCar {
			t.Errorf("every-floor failure should offer the fire service car: %v", it.Remedies)
		}
	}
	fc := a.Options.FireCar
	f.Compliance.FireServiceCar = &fc
	if code := post(t, ts, "/api/assess", f, &a); code != 200 {
		t.Fatal(code)
	}
	for _, it := range a.Checklist.Items {
		if it.ID == "ibc-fsae-all-floors" && it.Status != compliance.Pass {
			t.Errorf("with separate fire service cars: %s (%s)", it.Status, it.Detail)
		}
	}
}

// TestVendoredThree guards the offline promise (ADR-0015): three.js is
// served from the binary, as JavaScript, and the page maps "three" to it.
func TestVendoredThree(t *testing.T) {
	ts := testServer(t)
	get := func(path string) (string, string) {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %s", path, resp.Status)
		}
		var b strings.Builder
		if _, err := io.Copy(&b, resp.Body); err != nil {
			t.Fatal(err)
		}
		return b.String(), resp.Header.Get("Content-Type")
	}
	for _, p := range []string{"/vendor/three/three.module.min.js", "/vendor/three/OrbitControls.js", "/view3d.js"} {
		if _, ct := get(p); !strings.Contains(ct, "javascript") {
			t.Errorf("%s served as %q, want JavaScript (module scripts need it)", p, ct)
		}
	}
	if lic, _ := get("/vendor/three/LICENSE"); !strings.Contains(lic, "MIT License") {
		t.Error("three.js license missing")
	}
	page, _ := get("/")
	if !strings.Contains(page, `"three": "./vendor/three/three.module.min.js"`) {
		t.Error("index.html does not map \"three\" to the vendored build")
	}
	if strings.Contains(page, "cdn.") || strings.Contains(page, "unpkg") {
		t.Error("index.html loads from a CDN; the app must work offline")
	}
}
