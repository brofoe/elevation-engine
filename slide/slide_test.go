package slide

import (
	"bytes"
	"math"
	"testing"

	"github.com/brofoe/elevation-engine/scenario"
)

func capture(t *testing.T, f scenario.File, ticks int) *Scan {
	t.Helper()
	s, err := Capture(f, ticks)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A scan records exactly what the live run showed at that tick, what-ifs
// included, and the same run always scans to the same content hash.
func TestCaptureMatchesTheLiveRun(t *testing.T) {
	f := scenario.Defaults()
	f.Run.Actions = []scenario.Action{{Tick: 600, Kind: scenario.Stick, Car: 2}, {Tick: 1500, Kind: scenario.Recall}}
	const ticks = 2400
	s := capture(t, f, ticks)

	p, err := scenario.NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for p.Tick() < ticks {
		p.Step()
	}
	if s.Ticks != ticks || len(s.Track) != p.Cars() || len(s.Track[0]) != ticks+1 {
		t.Fatalf("scan has %d ticks, %d cars, %d samples", s.Ticks, len(s.Track), len(s.Track[0]))
	}
	for i := range p.Cars() {
		c, _, _ := p.Car(i)
		got := float64(s.Track[i][ticks].PosCM) / 100
		if math.Abs(got-c.Position) > 0.005 {
			t.Errorf("car %d at %.2f m in the scan, %.2f m live", i+1, got, c.Position)
		}
	}
	if s.RecallTick != 1500 || len(s.Actions) != 2 {
		t.Errorf("recall tick %d, actions %v", s.RecallTick, s.Actions)
	}
	stuck := false // the fault arms at 600 and halts car 3 on its next move
	for _, x := range s.Track[2][600:1500] {
		stuck = stuck || x.Flags&FlagStuck != 0
	}
	if !stuck {
		t.Error("car 3 never shows as stuck")
	}
	if s.Summary.Arrived != len(s.Trips) {
		t.Errorf("summary says %d arrived, scan has %d trips", s.Summary.Arrived, len(s.Trips))
	}

	var a, b bytes.Buffer
	ha, err := s.Encode(&a)
	if err != nil {
		t.Fatal(err)
	}
	hb, _ := capture(t, f, ticks).Encode(&b)
	if ha != hb {
		t.Errorf("the same run scanned to different hashes: %s, %s", ha, hb)
	}
	d, hd, err := Decode(&a)
	if err != nil {
		t.Fatal(err)
	}
	if hd != ha || d.Ticks != s.Ticks || d.Track[2][1999] != s.Track[2][1999] || len(d.Trips) != len(s.Trips) {
		t.Errorf("decoded scan differs: hash %s vs %s", hd, ha)
	}
}

func TestDecodeRejectsDamage(t *testing.T) {
	s := capture(t, scenario.Defaults(), 300)
	raw, _ := s.Raw()
	var b bytes.Buffer
	_, _ = s.Encode(&b)
	if _, _, err := Decode(bytes.NewReader(raw)); err == nil {
		t.Error("decoded an uncompressed scan")
	}
	z := b.Bytes()
	if _, _, err := Decode(bytes.NewReader(z[:len(z)/2])); err == nil {
		t.Error("decoded a truncated scan")
	}
}

func TestGeometryAndTiles(t *testing.T) {
	s := capture(t, scenario.Defaults(), 3000) // 20 floors, 6 cars, 5 minutes
	g := s.Geometry()
	// Car paths (20 floors × 40), waiting (20 × 12), car load (6 lanes × 30),
	// with a gap between panels (ADR-0020).
	const height = 800 + PanelGap + 240 + PanelGap + 6*LanePx
	if g.Width != 3001 || g.Height != height || g.MaxLevel != 12 { // 2^12 = 4096 ≥ 3001
		t.Fatalf("geometry %+v", g)
	}
	if p := g.Panels; len(p) != 3 || p[0].Y != 0 || p[0].H != 800 || p[1].Y != 800+PanelGap || p[2].H != 6*LanePx || len(g.Lanes) != 6 {
		t.Fatalf("panels %+v, lanes %+v", p, g.Lanes)
	}
	if w, h := g.LevelSize(0); w != 1 || h != 1 {
		t.Errorf("level 0 is %dx%d, want 1x1", w, h)
	}
	if w, h := g.LevelSize(11); w != 1501 || h != (height+1)/2 {
		t.Errorf("level 11 is %dx%d", w, h)
	}
	v := NewView(s)
	img, err := v.Tile(12, 11, 4) // the last column and row are partial
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 3001-11*256 || b.Dy() != height-4*256 {
		t.Errorf("edge tile is %v", b)
	}
	// Every car has its own color in a single group, and none is a
	// reserved state color.
	l := v.Legend()
	seen := map[string]bool{}
	for _, c := range l.Cars {
		if seen[c] || c == l.Stuck || c == l.Recalled || c == l.OOS {
			t.Errorf("car color %s repeated or reserved: %v", c, l.Cars)
		}
		seen[c] = true
	}
	if len(l.Cars) != 6 || len(l.Heat) != 5 || l.Heat[4].Max != 0 {
		t.Errorf("legend %+v", l)
	}
	if _, err := v.Tile(12, 12, 0); err == nil {
		t.Error("a tile past the edge rendered")
	}
	// The whole slide at a low level must show the cars (opaque pixels).
	img, _ = v.Tile(8, 0, 0)
	opaque := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] == 255 {
			opaque++
		}
	}
	if opaque == 0 {
		t.Error("no car lines drawn")
	}
}

func TestProbe(t *testing.T) {
	f := scenario.Defaults()
	s := capture(t, f, 3000)
	v := NewView(s)
	g := v.Geometry()
	// Find a moment with people waiting at the lobby.
	tick := -1
	for k, n := range v.waiting[0] {
		if n >= 2 {
			tick = k
			break
		}
	}
	if tick < 0 {
		t.Fatal("nobody ever waited at the lobby")
	}
	lobbyY := float64(g.Panels[0].H) - FloorPx/2
	p := v.At(float64(tick), lobbyY)
	if p.Panel != "paths" || p.Floor != 1 || p.WaitingUp+p.WaitingDown != int(v.waiting[0][tick]) || len(p.Waiting) == 0 {
		t.Fatalf("probe %+v, grid says %d waiting", p, v.waiting[0][tick])
	}
	// The lobby row of the waiting panel is the same floor.
	w := g.Panels[1]
	if q := v.At(float64(tick), float64(w.Y+w.H)-HeatPx/2); q.Panel != "waiting" || q.Floor != 1 || q.WaitingUp+q.WaitingDown != p.WaitingUp+p.WaitingDown {
		t.Errorf("waiting panel probe %+v", q)
	}
	// A car's lane gives that car, at the floor it was on.
	ln := g.Lanes[2]
	if q := v.At(float64(tick), float64(ln.Y+LanePx/2)); q.Panel != "load" || q.Car == nil || q.Car.Car != 2 || q.Floor != q.Car.Floor {
		t.Errorf("lane probe %+v", q)
	}
	if p.PeakWaiting < 2 || p.ServedHere == 0 {
		t.Errorf("peak %d, served %d", p.PeakWaiting, p.ServedHere)
	}
	j, ok := v.Passenger(p.Waiting[0].ID)
	if !ok || j.Origin != 1 || len(j.Path) < 2 {
		t.Fatalf("journey %+v", j)
	}
	if j.Board != 0 && j.Car == "" {
		t.Error("boarded without a car")
	}
	// Stops count the people who boarded and left.
	boarded := 0
	for _, list := range v.stops {
		for _, st := range list {
			boarded += st.Boarded
		}
	}
	want := 0
	for _, tr := range s.Trips {
		if tr.Car >= 0 {
			want++
		}
	}
	if boarded != want {
		t.Errorf("stops count %d boardings, trips %d", boarded, want)
	}
}

func TestLabels(t *testing.T) {
	for _, c := range []struct {
		zone string
		i    int
		want string
	}{{"", 2, "3"}, {"High-rise", 1, "H2"}, {"Mid-rise 1", 1, "M1-2"}} {
		if got := label(c.zone, c.i); got != c.want {
			t.Errorf("label(%q, %d) = %q, want %q", c.zone, c.i, got, c.want)
		}
	}
}
