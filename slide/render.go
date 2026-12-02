package slide

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/bits"
)

// The slide image (ADR-0020) is three panels on one time axis, one pixel
// per tick across (10 px a second):
//
//   - Car paths: each car's height over time in its own color, FloorPx
//     per floor, the top floor at the top. Doors open draw a thick dash.
//   - Waiting: people waiting on each floor, HeatPx per floor, in five
//     labelled steps of one hue.
//   - Car load: one lane per car (LanePx), filled to the share of the car
//     taken by riders, on a band when the car is stuck, recalled or out of
//     service.
//
// The car paths stay at the top with the original geometry, so notes
// pinned on earlier render versions still point at the same floor and
// moment. A one-hour run of a 60-floor tower is 36 001 px across; it is
// never drawn whole, only tile by tile from the scan.
const (
	FloorPx  = 40
	HeatPx   = 12
	LanePx   = 30
	PanelGap = 16 // between panels
	ZoneGap  = 8  // between zones' lanes
	TileSize = 256
	// RenderVersion changes whenever tiles would draw differently, so
	// cached tiles (in the store and in browsers) are never mixed across
	// versions: it is part of the tile URL and the cache key.
	RenderVersion = 3
)

// Panel is one band of the slide.
type Panel struct {
	Kind  string `json:"kind"` // "paths", "waiting" or "load"
	Title string `json:"title"`
	Y     int    `json:"y"` // top, in full-resolution pixels
	H     int    `json:"h"`
	RowPx int    `json:"rowPx"` // a floor (paths, waiting) or a car's lane (load)
}

// Lane is one car's row in the load panel.
type Lane struct {
	Car int `json:"car"` // index into the scan's cars
	Y   int `json:"y"`   // top, in full-resolution pixels
}

// Geometry is the Deep Zoom pyramid and the panels on it: level MaxLevel
// is full resolution and each level below halves both sides, down to
// 1 × 1 at level 0.
type Geometry struct {
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	TileSize int     `json:"tileSize"`
	MaxLevel int     `json:"maxLevel"`
	FloorPx  int     `json:"floorPx"`
	TickPx   int     `json:"tickPx"`
	Panels   []Panel `json:"panels"` // paths, waiting, load: top to bottom
	Lanes    []Lane  `json:"lanes"`
}

// Geometry returns the scan's image pyramid and panel layout.
func (s *Scan) Geometry() Geometry {
	paths := Panel{Kind: "paths", Title: "Car paths", Y: 0, H: s.Floors * FloorPx, RowPx: FloorPx}
	wait := Panel{Kind: "waiting", Title: "Waiting", Y: paths.H + PanelGap, H: s.Floors * HeatPx, RowPx: HeatPx}
	load := Panel{Kind: "load", Title: "Car load", Y: wait.Y + wait.H + PanelGap, RowPx: LanePx}
	y := load.Y
	lanes := []Lane{}
	for ci, c := range s.Cars {
		if ci > 0 && c.Zone != s.Cars[ci-1].Zone {
			y += ZoneGap
		}
		lanes = append(lanes, Lane{Car: ci, Y: y})
		y += LanePx
	}
	load.H = y - load.Y
	w, h := s.Ticks+1, y
	return Geometry{Width: w, Height: h, TileSize: TileSize, MaxLevel: bits.Len(uint(max(w, h) - 1)),
		FloorPx: FloorPx, TickPx: 1, Panels: []Panel{paths, wait, load}, Lanes: lanes}
}

// LevelSize returns the image size at a level.
func (g Geometry) LevelSize(level int) (w, h int) {
	sh := uint(g.MaxLevel - level)
	return (g.Width + 1<<sh - 1) >> sh, (g.Height + 1<<sh - 1) >> sh
}

// DZI returns the Deep Zoom descriptor, the XML any Deep Zoom viewer
// (OpenSeadragon and others) opens; tiles live next to it in
// <name>_files/<level>/<col>_<row>.png.
func (g Geometry) DZI() string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<Image xmlns="http://schemas.microsoft.com/deepzoom/2008" Format="png" Overlap="0" TileSize="%d">
  <Size Width="%d" Height="%d"/>
</Image>
`, g.TileSize, g.Width, g.Height)
}

// Colors. Tiles are transparent so the viewer's paper shows through in
// either theme; every color here reads on both the light and the dark
// paper (checked against #ffffff and #112035).
var (
	gridMinor = color.NRGBA{0x6b, 0x7a, 0x90, 0x2a}
	gridMajor = color.NRGBA{0x6b, 0x7a, 0x90, 0x55}
	panelTint = color.NRGBA{0x6b, 0x7a, 0x90, 0x12} // where a panel has no data
	// carPalette gives each car of a group its own color, in this fixed
	// order (a car keeps its color whatever else is shown). It leaves out
	// the reserved state hues: red (stuck), orange (recalled) and gray
	// (out of service). The order passes the CVD and normal-vision checks
	// for neighbouring slots on both papers.
	carPalette = []color.NRGBA{
		{0x33, 0x8c, 0xed, 255}, // blue
		{0x00, 0xa8, 0x88, 255}, // aqua
		{0xc0, 0x83, 0x00, 255}, // amber
		{0x8b, 0x78, 0xec, 255}, // violet
		{0xe2, 0x4d, 0x8b, 255}, // magenta
		{0x0a, 0xac, 0x23, 255}, // green
		{0x5f, 0x6f, 0xd8, 255}, // indigo
		{0xc4, 0x62, 0x2d, 255}, // terracotta
	}
	stuckBand  = color.NRGBA{0xd8, 0x3a, 0x34, 0xb4}
	recallBand = color.NRGBA{0xf0, 0x8a, 0x3c, 0xa8}
	oosHatch   = color.NRGBA{0x7b, 0x87, 0x98, 0xb0}
)

// HeatStep is one step of the waiting scale: Min to Max people (Max 0:
// Min and more), drawn in Color.
type HeatStep struct {
	Min   int         `json:"min"`
	Max   int         `json:"max"`
	Color color.NRGBA `json:"-"`
	CSS   string      `json:"color"` // for the legend
}

// HeatSteps is the waiting scale: one hue, five steps, fixed so slides
// compare by eye.
var HeatSteps = func() []HeatStep {
	hue := color.NRGBA{0xd9, 0x48, 0x0f, 0}
	steps := []HeatStep{{Min: 1, Max: 2}, {Min: 3, Max: 5}, {Min: 6, Max: 10}, {Min: 11, Max: 19}, {Min: 20}}
	for i, a := range []uint8{0x44, 0x6c, 0x98, 0xc4, 0xf2} {
		c := hue
		c.A = a
		steps[i].Color, steps[i].CSS = c, cssColor(c)
	}
	return steps
}()

// Legend is what the viewer's key shows, in the colors the tiles use.
type Legend struct {
	Cars     []string   `json:"cars"` // per car, by index
	Heat     []HeatStep `json:"heat"`
	Stuck    string     `json:"stuck"`
	Recalled string     `json:"recalled"`
	OOS      string     `json:"oos"`
}

// Legend returns the slide's key.
func (v *View) Legend() Legend {
	l := Legend{Heat: HeatSteps, Stuck: cssColor(stuckBand), Recalled: cssColor(recallBand), OOS: cssColor(oosHatch)}
	for _, c := range v.carColor {
		l.Cars = append(l.Cars, cssColor(c))
	}
	return l
}

func cssColor(c color.NRGBA) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %.2f)", c.R, c.G, c.B, float64(c.A)/255)
}

// carColors gives each car the palette slot of its place in its group.
func carColors(s *Scan) []color.NRGBA {
	out := make([]color.NRGBA, len(s.Cars))
	k := 0
	for ci, c := range s.Cars {
		if ci > 0 && c.Zone != s.Cars[ci-1].Zone {
			k = 0
		}
		out[ci] = carPalette[k%len(carPalette)]
		k++
	}
	return out
}

func heatColor(n uint16) (color.NRGBA, bool) {
	for i := len(HeatSteps) - 1; i >= 0; i-- {
		if int(n) >= HeatSteps[i].Min {
			return HeatSteps[i].Color, true
		}
	}
	return color.NRGBA{}, false
}

// Tile renders one tile of the pyramid.
func (v *View) Tile(level, col, row int) (*image.NRGBA, error) {
	g := v.geo
	if level < 0 || level > g.MaxLevel {
		return nil, fmt.Errorf("no level %d", level)
	}
	lw, lh := g.LevelSize(level)
	x0, y0 := col*TileSize, row*TileSize
	if col < 0 || row < 0 || x0 >= lw || y0 >= lh {
		return nil, fmt.Errorf("no tile %d_%d at level %d", col, row, level)
	}
	k := float64(int(1) << uint(g.MaxLevel-level))
	return v.render(float64(x0), float64(y0), k, k, min(TileSize, lw-x0), min(TileSize, lh-y0), 1), nil
}

// Thumbnail renders the whole slide into w × h pixels, stretched: the
// label image in a slide list.
func (v *View) Thumbnail(w, h int) *image.NRGBA {
	return v.render(0, 0, float64(v.geo.Width)/float64(w), float64(v.geo.Height)/float64(h), w, h, 0.6)
}

// render draws the w × h pixels whose top left is (x0, y0) in a level
// where one pixel covers kx × ky full-resolution pixels.
func (v *View) render(x0, y0, kx, ky float64, w, h int, weight float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	g := v.geo
	// Full-resolution x range (ticks) of each column.
	t0 := make([]int, w+1)
	for cx := 0; cx <= w; cx++ {
		t0[cx] = min(g.Width, int(math.Floor((x0+float64(cx))*kx)))
	}
	// rows returns the pixel rows [a, b) of the tile that a full-resolution
	// band [top, top+height) covers.
	rows := func(top, height int) (int, int) {
		a := int(math.Floor(float64(top)/ky - y0))
		b := int(math.Ceil(float64(top+height)/ky - y0))
		return max(0, a), min(h, b)
	}
	for _, p := range g.Panels {
		a, b := rows(p.Y, p.H)
		if a >= b {
			continue
		}
		switch p.Kind {
		case "paths":
			v.drawPaths(img, p, t0, y0, kx, ky, w, weight)
		case "waiting":
			v.drawWaiting(img, p, t0, y0, ky, w, a, b)
		case "load":
			v.drawLoad(img, t0, y0, ky, w)
		}
		v.drawTimeGrid(img, x0, kx, w, a, b)
	}
	return img
}

// drawTimeGrid draws a line a minute and a stronger one every ten
// minutes, once they are 8 px apart, over pixel rows [a, b).
func (v *View) drawTimeGrid(img *image.NRGBA, x0, kx float64, w, a, b int) {
	perMin := 60 / v.scan.TickSeconds / kx
	for i, step := range []float64{perMin, 10 * perMin} {
		if step < 8 {
			continue
		}
		c := []color.NRGBA{gridMinor, gridMajor}[i]
		for x := math.Ceil(x0/step) * step; x < x0+float64(w); x += step {
			if xi := int(math.Round(x - x0)); xi > 0 && xi < w {
				vline(img, xi, a, b, c)
			}
		}
	}
}

// drawPaths draws the car paths panel: floor lines, then per column the
// span of each car's height over the column's ticks, joined to the
// previous column, in the car's color. Doors open draw a thick dash.
func (v *View) drawPaths(img *image.NRGBA, p Panel, t0 []int, y0, kx, ky float64, w int, weight float64) {
	s := v.scan
	h := img.Rect.Dy()
	floorPx := FloorPx / ky
	if floorPx >= 4 {
		for f := 1; f < s.Floors; f++ {
			y := int(math.Round(float64(p.Y)/ky + float64(f)*floorPx - y0))
			if y >= 0 && y < h {
				hline(img, 0, w, y, gridMinor)
			}
		}
	}
	yOf := func(posCM uint16) float64 {
		pos := float64(posCM) / 100
		return (float64(p.Y+p.H) - FloorPx/2 - pos/s.FloorHeight*FloorPx) / ky
	}
	for ci, tr := range s.Track {
		c := v.carColor[ci]
		prev := math.NaN()
		if a := t0[0]; a > 0 && a <= len(tr) {
			prev = yOf(tr[a-1].PosCM) - y0
		}
		for cx := 0; cx < w; cx++ {
			a, b := t0[cx], max(t0[cx]+1, t0[cx+1])
			if a >= len(tr) {
				break
			}
			b = min(b, len(tr))
			lo, hi := math.Inf(1), math.Inf(-1)
			var flags uint8
			for _, x := range tr[a:b] {
				y := yOf(x.PosCM) - y0
				lo, hi = math.Min(lo, y), math.Max(hi, y)
				flags |= x.Flags
			}
			last := yOf(tr[b-1].PosCM) - y0
			if !math.IsNaN(prev) {
				lo, hi = math.Min(lo, prev), math.Max(hi, prev)
			}
			prev = last
			th := weight * 2.5
			if flags&FlagDoors != 0 && kx <= 16 {
				th = weight * 7 // a stop: the dash shows the dwell
			}
			span(img, cx, lo-th/2, hi+th/2, c)
		}
	}
}

// drawWaiting draws the waiting panel over pixel rows [a, b): per column,
// the most people waiting on each floor within the column's ticks, then
// per pixel row the most over the floors the row covers, in the step
// color.
func (v *View) drawWaiting(img *image.NRGBA, p Panel, t0 []int, y0, ky float64, w, a, b int) {
	s := v.scan
	g := v.geo
	rowPx := HeatPx / ky
	gap := rowPx >= 5 // a 1 px gap between floor rows when they're tall enough
	colMax := make([]uint16, s.Floors)
	for cx := 0; cx < w; cx++ {
		ta, tb := t0[cx], max(t0[cx]+1, t0[cx+1])
		if ta >= g.Width {
			break
		}
		tb = min(tb, g.Width)
		for f := range s.Floors {
			m := uint16(0)
			for _, n := range v.waiting[f][ta:tb] {
				m = max(m, n)
			}
			colMax[f] = m
		}
		for py := a; py < b; py++ {
			ya, yb := (y0+float64(py))*ky-float64(p.Y), (y0+float64(py+1))*ky-float64(p.Y)
			if yb <= 0 || ya >= float64(p.H) {
				continue
			}
			// Floor rows the pixel row covers, counted from the top.
			fa := max(0, int(ya/HeatPx))
			fb := min(int((yb-1e-9)/HeatPx), s.Floors-1)
			if gap && float64(fa*HeatPx) >= ya {
				continue // the row's top edge: leave the gap
			}
			m := uint16(0)
			for fi := fa; fi <= fb; fi++ {
				m = max(m, colMax[s.Floors-1-fi])
			}
			if c, ok := heatColor(m); ok {
				blend(img, cx, py, c)
			} else {
				blend(img, cx, py, panelTint)
			}
		}
	}
}

// drawLoad draws the car load panel: per lane, a faint track and the
// riders as a fill from the lane's foot, full lane for a full car. While
// the car is stuck, recalled or out of service (hatched, so it never reads
// as a color alone) that band takes the whole lane and the riders show as
// a line at the fill's level, so a full car can't hide the band.
func (v *View) drawLoad(img *image.NRGBA, t0 []int, y0, ky float64, w int) {
	s := v.scan
	h := img.Rect.Dy()
	for _, ln := range v.geo.Lanes {
		top := (float64(ln.Y)+2)/ky - y0 // 2 px of paper between lanes
		foot := float64(ln.Y+LanePx)/ky - y0
		if foot < 0 || top >= float64(h) {
			continue
		}
		ia, ib := max(0, int(math.Round(top))), min(h, int(math.Round(foot)))
		if ib <= ia {
			ib = ia + 1
		}
		tr := s.Track[ln.Car]
		car := s.Cars[ln.Car]
		line := v.carColor[ln.Car]
		fill := line
		fill.A = 0xd8
		for cx := 0; cx < w; cx++ {
			a, b := t0[cx], max(t0[cx]+1, t0[cx+1])
			if a >= len(tr) {
				break
			}
			b = min(b, len(tr))
			var flags uint8
			load := uint8(0)
			for _, x := range tr[a:b] {
				flags |= x.Flags
				load = max(load, x.Load)
			}
			special := flags&(FlagStuck|FlagRecalled|FlagOOS) != 0
			for y := ia; y < ib; y++ {
				switch {
				case flags&FlagStuck != 0:
					blend(img, cx, y, stuckBand)
				case flags&FlagRecalled != 0:
					blend(img, cx, y, recallBand)
				case flags&FlagOOS != 0:
					if (cx+y)%6 < 2 { // 45° hatch
						blend(img, cx, y, oosHatch)
					}
				default:
					blend(img, cx, y, panelTint)
				}
			}
			if load == 0 || car.Capacity <= 0 {
				continue
			}
			level := foot - math.Min(1, float64(load)/float64(car.Capacity))*(foot-top)
			if special {
				span(img, cx, level-1, level+1, line)
			} else {
				span(img, cx, level, foot, fill)
			}
		}
	}
}

// span fills column x from y0 to y1 (pixel coordinates, fractional ends
// rounded) with c, blended over what is there.
func span(img *image.NRGBA, x int, y0, y1 float64, c color.NRGBA) {
	h := img.Rect.Dy()
	a, b := int(math.Round(y0)), int(math.Round(y1))
	if b <= a {
		b = a + 1
	}
	for y := max(0, a); y < min(h, b); y++ {
		blend(img, x, y, c)
	}
}

func hline(img *image.NRGBA, x0, x1, y int, c color.NRGBA) {
	for x := x0; x < x1; x++ {
		blend(img, x, y, c)
	}
}

func vline(img *image.NRGBA, x, y0, y1 int, c color.NRGBA) {
	for y := y0; y < y1; y++ {
		blend(img, x, y, c)
	}
}

// blend draws c over the pixel at (x, y) (non-premultiplied "over").
func blend(img *image.NRGBA, x, y int, c color.NRGBA) {
	if c.A == 255 {
		img.SetNRGBA(x, y, c)
		return
	}
	d := img.NRGBAAt(x, y)
	sa, da := float64(c.A)/255, float64(d.A)/255
	oa := sa + da*(1-sa)
	if oa == 0 {
		return
	}
	mix := func(s, d uint8) uint8 {
		return uint8(math.Round((float64(s)*sa + float64(d)*da*(1-sa)) / oa))
	}
	img.SetNRGBA(x, y, color.NRGBA{mix(c.R, d.R), mix(c.G, d.G), mix(c.B, d.B), uint8(math.Round(oa * 255))})
}
