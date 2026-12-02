package slide

import (
	"image/color"
	"math"
	"sort"
)

// View is a scan indexed for rendering and probing: waiting counts per
// floor per tick and each car's stops. Build it once per scan and share
// it; it is read-only after NewView.
type View struct {
	scan     *Scan
	geo      Geometry
	waiting  [][]uint16 // [floor-1][tick]: passengers waiting (up + down)
	stops    [][]Stop   // [car]
	carColor []color.NRGBA
}

// Stop is one door cycle of a car.
type Stop struct {
	Floor    int     `json:"floor"`
	Open     float64 `json:"open"`  // s: doors start opening
	Close    float64 `json:"close"` // s: doors closed again (or the scan's end)
	Boarded  int     `json:"boarded"`
	Alighted int     `json:"alighted"`
}

// NewView indexes s.
func NewView(s *Scan) *View {
	v := &View{scan: s, geo: s.Geometry(), carColor: carColors(s)}
	per := s.Ticks + 1
	v.waiting = make([][]uint16, s.Floors)
	diff := make([][]int32, s.Floors)
	for f := range diff {
		diff[f] = make([]int32, per+1)
	}
	for _, t := range s.Trips {
		end := per // still waiting when the scan ends
		if t.Board != 0 {
			end = t.Board
		}
		if t.Origin < 1 || t.Origin > s.Floors || t.Arrive >= end {
			continue
		}
		diff[t.Origin-1][t.Arrive]++
		diff[t.Origin-1][end]--
	}
	for f := range diff {
		row := make([]uint16, per)
		n := int32(0)
		for t := range per {
			n += diff[f][t]
			row[t] = uint16(min(n, math.MaxUint16))
		}
		v.waiting[f] = row
	}
	v.stops = make([][]Stop, len(s.Cars))
	for ci, tr := range s.Track {
		var list []Stop
		for t := 0; t < len(tr); t++ {
			if tr[t].Flags&FlagDoors == 0 {
				continue
			}
			a := t
			for t < len(tr) && tr[t].Flags&FlagDoors != 0 {
				t++
			}
			list = append(list, Stop{Floor: s.floorAt(tr[a].PosCM), Open: float64(a) * s.TickSeconds, Close: float64(t-1) * s.TickSeconds})
		}
		v.stops[ci] = list
	}
	for _, tr := range s.Trips {
		if tr.Car < 0 {
			continue
		}
		v.count(tr.Car, tr.Origin, tr.Board, func(st *Stop) { st.Boarded++ })
		if tr.Alight != 0 {
			v.count(tr.Car, tr.Dest, tr.Alight, func(st *Stop) { st.Alighted++ })
		}
	}
	return v
}

// count credits the stop of car at floor whose door cycle holds tick.
func (v *View) count(car, floor, tick int, add func(*Stop)) {
	sec := float64(tick) * v.scan.TickSeconds
	list := v.stops[car]
	i := sort.Search(len(list), func(i int) bool { return list[i].Close >= sec })
	if i < len(list) && list[i].Floor == floor && list[i].Open <= sec {
		add(&list[i])
	}
}

func (s *Scan) floorAt(posCM uint16) int {
	return int(math.Round(float64(posCM)/100/s.FloorHeight)) + 1
}

// Scan returns the scan the view indexes.
func (v *View) Scan() *Scan { return v.scan }

// Geometry returns the image pyramid.
func (v *View) Geometry() Geometry { return v.geo }

// Probe is what the Inspector shows for a point on the slide: the floor's
// queue at that moment, the car nearest the point with its stops around
// that moment, and who was waiting there.
type Probe struct {
	Panel       string     `json:"panel"` // the panel clicked: paths, waiting or load
	Tick        int        `json:"tick"`
	Seconds     float64    `json:"seconds"`
	Floor       int        `json:"floor"`
	WaitingUp   int        `json:"waitingUp"`
	WaitingDown int        `json:"waitingDown"`
	Car         *CarProbe  `json:"car,omitempty"`
	Waiting     []TripView `json:"waiting"`     // longest-waiting first, at most MaxListed
	MoreWaiting int        `json:"moreWaiting"` // not listed
	PeakWaiting int        `json:"peakWaiting"` // most waiting on this floor in the whole scan
	PeakSeconds float64    `json:"peakSeconds"` // when
	AvgWaitHere float64    `json:"avgWaitHere"` // s, passengers from this floor who boarded
	ServedHere  int        `json:"servedHere"`  // passengers from this floor who boarded
}

// CarProbe is one car at the probed moment.
type CarProbe struct {
	Car      int     `json:"car"`
	Label    string  `json:"label"`
	Zone     string  `json:"zone"`
	Position float64 `json:"position"` // floors above the lobby, fractional
	Floor    int     `json:"floor"`
	State    string  `json:"state"` // Moving up, Moving down, Doors open, Parked, Stuck, Out of service, Recalled
	Load     int     `json:"load"`
	Capacity int     `json:"capacity"`
	Before   []Stop  `json:"before"` // up to 3 stops before the moment, latest last
	Current  *Stop   `json:"current,omitempty"`
	After    []Stop  `json:"after"` // up to 3 stops after, earliest first
}

// TripView is one passenger's trip in seconds; 0 means not yet.
type TripView struct {
	ID     int     `json:"id"`
	Origin int     `json:"origin"`
	Dest   int     `json:"dest"`
	Arrive float64 `json:"arrive"`
	Board  float64 `json:"board"`
	Alight float64 `json:"alight"`
	Wait   float64 `json:"wait"` // s: to boarding, or to the moment probed if still waiting
	Car    string  `json:"car"`  // label, "" before boarding
}

// MaxListed caps the passengers listed in a probe.
const MaxListed = 12

// At probes the slide at full-resolution image coordinates (x = tick,
// y = pixels down from the top). In the car paths and waiting panels the
// point is a floor and a moment; in the car load panel it is a car and a
// moment, and the floor is where that car was. A point between panels
// belongs to the nearer one.
func (v *View) At(x, y float64) Probe {
	s := v.scan
	g := v.geo
	tick := min(max(0, int(math.Round(x))), s.Ticks)
	paths, wait := g.Panels[0], g.Panels[1]
	var level float64 // floors above the lobby
	lane := -1
	panel := "paths"
	switch {
	case y < float64(paths.Y+paths.H)+PanelGap/2:
		level = (float64(paths.Y+paths.H) - FloorPx/2 - y) / FloorPx
	case y < float64(wait.Y+wait.H)+PanelGap/2 || len(g.Lanes) == 0:
		panel = "waiting"
		row := min(max(0, int((y-float64(wait.Y))/HeatPx)), s.Floors-1)
		level = float64(s.Floors - 1 - row)
	default:
		panel = "load"
		lane = g.Lanes[0].Car
		for _, ln := range g.Lanes {
			if y >= float64(ln.Y) {
				lane = ln.Car
			}
		}
		level = float64(s.Track[lane][tick].PosCM) / 100 / s.FloorHeight
	}
	floor := min(max(1, int(math.Round(level))+1), s.Floors)
	p := Probe{Panel: panel, Tick: tick, Seconds: float64(tick) * s.TickSeconds, Floor: floor, Waiting: []TripView{}}
	var waitSum float64
	for _, t := range s.Trips {
		if t.Origin != floor {
			continue
		}
		if t.Board != 0 {
			p.ServedHere++
			waitSum += float64(t.Board-t.Arrive) * s.TickSeconds
		}
		if t.Arrive <= tick && (t.Board == 0 || t.Board > tick) {
			if t.Dest > t.Origin {
				p.WaitingUp++
			} else {
				p.WaitingDown++
			}
			if len(p.Waiting) < MaxListed {
				p.Waiting = append(p.Waiting, v.trip(t, tick))
			} else {
				p.MoreWaiting++
			}
		}
	}
	if p.ServedHere > 0 {
		p.AvgWaitHere = waitSum / float64(p.ServedHere)
	}
	for t, n := range v.waiting[floor-1] {
		if int(n) > p.PeakWaiting {
			p.PeakWaiting, p.PeakSeconds = int(n), float64(t)*s.TickSeconds
		}
	}
	// The car of the lane clicked, or else the car whose line passes
	// nearest the point, within 3/4 of a floor.
	best, bestD := lane, 0.75
	for ci, tr := range s.Track {
		if lane >= 0 {
			break
		}
		d := math.Abs(float64(tr[tick].PosCM)/100/s.FloorHeight - level)
		if d < bestD {
			best, bestD = ci, d
		}
	}
	if best >= 0 {
		p.Car = v.carProbe(best, tick)
	}
	return p
}

func (v *View) carProbe(ci, tick int) *CarProbe {
	s := v.scan
	x := s.Track[ci][tick]
	c := s.Cars[ci]
	cp := &CarProbe{Car: ci, Label: c.Label, Zone: s.Zones[c.Zone], Position: float64(x.PosCM) / 100 / s.FloorHeight,
		Floor: s.floorAt(x.PosCM), Load: int(x.Load), Capacity: c.Capacity, Before: []Stop{}, After: []Stop{}}
	switch {
	case x.Flags&FlagStuck != 0:
		cp.State = "Stuck"
	case x.Flags&FlagRecalled != 0:
		cp.State = "Recalled"
	case x.Flags&FlagMoving != 0 && x.Flags&FlagUp != 0:
		cp.State = "Moving up"
	case x.Flags&FlagMoving != 0:
		cp.State = "Moving down"
	case x.Flags&FlagDoors != 0:
		cp.State = "Doors open"
	case x.Flags&FlagOOS != 0:
		cp.State = "Out of service"
	default:
		cp.State = "Parked"
	}
	if x.Flags&FlagOOS != 0 && cp.State != "Out of service" {
		cp.State += " (out of service)"
	}
	sec := float64(tick) * s.TickSeconds
	list := v.stops[ci]
	i := sort.Search(len(list), func(i int) bool { return list[i].Close >= sec })
	j := i
	if i < len(list) && list[i].Open <= sec {
		st := list[i]
		cp.Current = &st
		j = i + 1
	}
	cp.Before = append(cp.Before, list[max(0, i-3):i]...)
	cp.After = append(cp.After, list[j:min(len(list), j+3)]...)
	return cp
}

func (v *View) trip(t Trip, tick int) TripView {
	s := v.scan
	sec := func(k int) float64 { return float64(k) * s.TickSeconds }
	tv := TripView{ID: t.ID, Origin: t.Origin, Dest: t.Dest, Arrive: sec(t.Arrive), Board: sec(t.Board), Alight: sec(t.Alight)}
	if t.Board != 0 {
		tv.Wait = sec(t.Board - t.Arrive)
	} else {
		tv.Wait = sec(tick - t.Arrive)
	}
	if t.Car >= 0 {
		tv.Car = s.Cars[t.Car].Label
	}
	return tv
}

// Journey is one passenger's trip with the path to draw on the slide:
// (tick, floor) points from arrival, along the wait, then along the car
// to the destination.
type Journey struct {
	TripView
	Path [][2]float64 `json:"path"` // [tick, floors above the lobby]
}

// Passenger returns passenger id's journey, or false if there is none.
func (v *View) Passenger(id int) (Journey, bool) {
	s := v.scan
	if id < 1 || id > len(s.Trips) {
		return Journey{}, false
	}
	t := s.Trips[id-1]
	j := Journey{TripView: v.trip(t, s.Ticks)}
	o := float64(t.Origin - 1)
	end := s.Ticks
	if t.Board != 0 {
		end = t.Board
	}
	j.Path = append(j.Path, [2]float64{float64(t.Arrive), o}, [2]float64{float64(end), o})
	if t.Car >= 0 && t.Board != 0 {
		stop := s.Ticks
		if t.Alight != 0 {
			stop = t.Alight
		}
		tr := s.Track[t.Car]
		step := max(1, (stop-t.Board)/200)
		for k := t.Board; k <= stop; k += step {
			j.Path = append(j.Path, [2]float64{float64(k), float64(tr[k].PosCM) / 100 / s.FloorHeight})
		}
		j.Path = append(j.Path, [2]float64{float64(stop), float64(tr[stop].PosCM) / 100 / s.FloorHeight})
	}
	return j, true
}
