package slide

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/bits"
)

// The slide image at full resolution: one pixel per tick across (10 px a
// second), FloorPx pixels per floor down, the top floor at the top. A
// one-hour run of a 60-floor tower is 36 001 × 2 400 px; it is never drawn
// whole, only tile by tile from the scan.
const (
	FloorPx  = 40
	TileSize = 256
	// RenderVersion changes whenever tiles would draw differently, so
	// cached tiles (in the store and in browsers) are never mixed across
	// versions: it is part of the tile URL and the cache key.
	RenderVersion = 2
)

// Geometry is the Deep Zoom pyramid: level MaxLevel is full resolution and
// each level below halves both sides, down to 1 × 1 at level 0.
type Geometry struct {
	Width    int `json:"width"`
	Height   int `json:"height"`
	TileSize int `json:"tileSize"`
	MaxLevel int `json:"maxLevel"`
	FloorPx  int `json:"floorPx"`
	TickPx   int `json:"tickPx"`
}

// Geometry returns the scan's image pyramid.
func (s *Scan) Geometry() Geometry {
	w, h := s.Ticks+1, s.Floors*FloorPx
	return Geometry{Width: w, Height: h, TileSize: TileSize, MaxLevel: bits.Len(uint(max(w, h) - 1)), FloorPx: FloorPx, TickPx: 1}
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
// either theme; every color here reads on both the light and dark paper.
var (
	gridMinor = color.NRGBA{0x80, 0x78, 0x6c, 0x2e}
	gridMajor = color.NRGBA{0x80, 0x78, 0x6c, 0x5c}
	heatHue   = color.NRGBA{0xb8, 0x7a, 0x0e, 0} // ochre: one hue, alpha carries the count
	// Zone colors as in the 3D view; a single group draws in the ink blue.
	zoneColors = []color.NRGBA{{0x2f, 0x8f, 0x83, 255}, {0x7a, 0x5f, 0xb3, 255}, {0x6f, 0x8f, 0x3a, 255}, {0xb0, 0x50, 0x7f, 255}}
	singleCar  = color.NRGBA{0x2f, 0x72, 0xb0, 255}
	stuckCar   = color.NRGBA{0xcf, 0x3f, 0x3a, 255}
	recallCar  = color.NRGBA{0xe5, 0x80, 0x4f, 255}
	oosCar     = color.NRGBA{0x8e, 0x87, 0x7b, 255}
)

// HeatFull is the waiting count drawn at full strength; the scale is fixed
// so slides compare by eye.
const HeatFull = 20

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
	s := v.scan
	g := v.geo
	// Full-resolution x range (ticks) of each column.
	t0 := make([]int, w+1)
	for cx := 0; cx <= w; cx++ {
		t0[cx] = min(g.Width, int(math.Floor((x0+float64(cx))*kx)))
	}
	floorPx := FloorPx / ky // floor band height on screen

	// Waiting heat: per column, the most passengers waiting on each floor
	// within the column's ticks, then per pixel row the most over the
	// floors the row covers.
	colMax := make([]uint16, s.Floors)
	gap := floorPx >= 6 // a 1 px gap between floor bands when they're tall enough
	for cx := 0; cx < w; cx++ {
		a, b := t0[cx], max(t0[cx]+1, t0[cx+1])
		if a >= g.Width {
			break
		}
		b = min(b, g.Width)
		for f := range s.Floors {
			m := uint16(0)
			for _, n := range v.waiting[f][a:b] {
				m = max(m, n)
			}
			colMax[f] = m
		}
		for py := 0; py < h; py++ {
			ya, yb := (y0+float64(py))*ky, (y0+float64(py+1))*ky
			// Floor bands the row covers, counted from the top.
			fa := int(ya / FloorPx)
			fb := min(int((yb-1e-9)/FloorPx), s.Floors-1)
			if gap && float64(fa*FloorPx) >= ya {
				continue // the band's top edge: leave the gap
			}
			m := uint16(0)
			for fi := fa; fi <= fb; fi++ {
				m = max(m, colMax[s.Floors-1-fi])
			}
			if m > 0 {
				c := heatHue
				c.A = uint8(50 + 180*math.Min(1, math.Log1p(float64(m))/math.Log1p(HeatFull)))
				blend(img, cx, py, c)
			}
		}
	}

	// Grid: floor lines once floors are 4 px or taller; a line a minute and
	// a stronger one every ten minutes, once they are 8 px apart.
	if floorPx >= 4 {
		for f := 1; f < s.Floors; f++ {
			y := int(math.Round(float64(f)*floorPx - y0))
			if y >= 0 && y < h {
				hline(img, 0, w, y, gridMinor)
			}
		}
	}
	perMin := 60 / s.TickSeconds / kx
	for i, step := range []float64{perMin, 10 * perMin} {
		if step < 8 {
			continue
		}
		c := []color.NRGBA{gridMinor, gridMajor}[i]
		for x := math.Ceil(x0/step) * step; x < x0+float64(w); x += step {
			if xi := int(math.Round(x - x0)); xi > 0 && xi < w {
				vline(img, xi, 0, h, c)
			}
		}
	}

	// Cars: per column, the span of the car's height over the column's
	// ticks, joined to the previous column. Thickness shows the load (2.5
	// to 6 px whatever the zoom); while the doors are open a soft halo marks
	// the stop. The state color wins in the order stuck, recalled, out of
	// service.
	yOf := func(posCM uint16) float64 {
		pos := float64(posCM) / 100
		return (float64(g.Height) - FloorPx/2 - pos/s.FloorHeight*FloorPx) / ky
	}
	for ci, tr := range s.Track {
		car := s.Cars[ci]
		base := singleCar
		if len(s.Zones) > 1 {
			base = zoneColors[car.Zone%len(zoneColors)]
		}
		prev := math.NaN()
		if a := t0[0]; a > 0 {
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
			load := uint8(0)
			for _, x := range tr[a:b] {
				y := yOf(x.PosCM) - y0
				lo, hi = math.Min(lo, y), math.Max(hi, y)
				flags |= x.Flags
				load = max(load, x.Load)
			}
			last := yOf(tr[b-1].PosCM) - y0
			if !math.IsNaN(prev) {
				lo, hi = math.Min(lo, prev), math.Max(hi, prev)
			}
			prev = last
			c := base
			switch {
			case flags&FlagStuck != 0:
				c = stuckCar
			case flags&FlagRecalled != 0:
				c = recallCar
			case flags&FlagOOS != 0:
				c = oosCar
			}
			frac := 0.0
			if car.Capacity > 0 {
				frac = math.Min(1, float64(load)/float64(car.Capacity))
			}
			th := weight * (2.5 + 3.5*frac)
			if flags&FlagDoors != 0 && kx <= 16 {
				halo := c
				halo.A = 105
				span(img, cx, lo-th/2-3.5, hi+th/2+3.5, halo)
			}
			span(img, cx, lo-th/2, hi+th/2, c)
		}
	}
	return img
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
