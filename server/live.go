package server

import (
	"context"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/brofoe/elevation-engine/scenario"
	"github.com/brofoe/elevation-engine/sim"
)

// Client messages on /api/live.
//
//	{"type":"start","project":{...}}   start (or restart) the file's run, replaying its actions
//	{"type":"play"} {"type":"pause"}
//	{"type":"speed","value":10}       simulated seconds per real second
//	{"type":"step"}                   one 100 ms tick, while paused
//	{"type":"action","kind":"stick","car":2}
//	{"type":"project","project":{...}}  the project's answers changed (fire floor, standby cars)
type clientMsg struct {
	Type    string         `json:"type"`
	Project *scenario.File `json:"project,omitempty"`
	Value   float64        `json:"value,omitempty"`
	Kind    string         `json:"kind,omitempty"`
	Car     int            `json:"car,omitempty"`
}

// started describes the building being simulated; sent once per start.
type started struct {
	Type        string     `json:"type"` // "started"
	Mode        string     `json:"mode"`
	Seed        uint64     `json:"seed"`
	Floors      int        `json:"floors"`
	FloorHeight float64    `json:"floorHeight"`
	Cars        int        `json:"cars"` // in all zones
	Zones       []zoneInfo `json:"zones"`
}

// zoneInfo describes one zone's group (the single group has no name).
// Cars are numbered across the zones from the lowest.
type zoneInfo struct {
	Name     string `json:"name"`
	Cars     int    `json:"cars"`
	Capacity int    `json:"capacity"`
	Lowest   int    `json:"lowest"` // lowest floor served above the lobby
	Top      int    `json:"top"`
}

// frame is the state of the run, sent about 30 times a second while it
// plays and after every change while paused.
type frame struct {
	Type     string  `json:"type"` // "frame"
	Tick     int     `json:"tick"`
	Seconds  float64 `json:"seconds"`
	Playing  bool    `json:"playing"`
	Speed    float64 `json:"speed"`
	Finished bool    `json:"finished"`
	Recall   int     `json:"recall"` // recall floor while Phase I is active, else 0
	// Power is "" with normal power, "out" after a power failure until
	// standby power starts, then "standby" (ADR-0026). StandbyCars is how
	// many cars of each group a power loss would put on standby power.
	Power       string `json:"power,omitempty"`
	StandbyCars int    `json:"standbyCars"`
	// Fire is the fire floor while the run shows a fire (a recall that
	// takes the fire service cars, or an evacuation fire floor first),
	// Staging where the crews go, and FireCars the cars firefighters take
	// or hold (ADR-0027).
	Fire     int   `json:"fire,omitempty"`
	Staging  int   `json:"staging,omitempty"`
	FireCars []int `json:"fireCars,omitempty"`
	// FireService is the project's fire service cars from the group, at
	// all times, for the FS marks (ADR-0033).
	FireService []int          `json:"fireService,omitempty"`
	Cars        []carFrame     `json:"cars"`
	Waiting     [][2]int       `json:"waiting"`        // per floor from 1: [up, down]
	Live        *scenario.Live `json:"live,omitempty"` // refreshed about 5 times a second
	// Emergency is the figures of a fire recall or power failure in
	// progress (ADR-0032), refreshed with Live.
	Emergency *scenario.Emergency `json:"emergency,omitempty"`
	Actions   *[]scenario.Action  `json:"actions,omitempty"` // sent when they change
}

type carFrame struct {
	ID           int     `json:"id"`       // across all zones
	Zone         int     `json:"zone"`     // index into started.zones
	Position     float64 `json:"position"` // m above the lobby
	Floor        int     `json:"floor"`
	Target       int     `json:"target"`
	State        string  `json:"state"`
	Direction    int     `json:"direction"`
	Doors        float64 `json:"doors"` // 0 closed .. 1 open
	Load         int     `json:"load"`
	OutOfService bool    `json:"outOfService"`
	Stuck        bool    `json:"stuck"`
	Armed        bool    `json:"armed"` // stuck fault waiting for the car to move
	Recalled     bool    `json:"recalled"`
	NoPower      bool    `json:"noPower"` // stuck because of a power failure, waiting for standby power
	PhaseII      int     `json:"phaseII"` // firefighters' floor under Phase II, else 0
}

// capture answers a client's "capture": the project exactly as this
// session runs it (with the what-ifs applied so far) and the current tick,
// for the client to POST to /api/slides. Replaying it gives the same run.
type capture struct {
	Type    string        `json:"type"` // "capture"
	Ticks   int           `json:"ticks"`
	Project scenario.File `json:"project"`
}

type errorMsg struct {
	Type    string `json:"type"` // "error"
	Message string `json:"message"`
}

const (
	frameInterval = time.Second / 30
	maxSpeed      = 1000
	// Live metrics scan the whole run; refreshing them every few frames
	// keeps long runs cheap.
	metricsEvery = 6
)

// live runs one browser tab's simulation. Only this goroutine touches the
// simulation; a reader goroutine just forwards messages.
func (s *server) live(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil) // same-origin only by default
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	msgs := make(chan clientMsg)
	go func() {
		defer close(msgs)
		for {
			var m clientMsg
			if err := wsjson.Read(ctx, conn, &m); err != nil {
				return
			}
			select {
			case msgs <- m:
			case <-ctx.Done():
				return
			}
		}
	}()

	ses := &session{speed: 1}
	send := func(v any) bool {
		wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
		defer wcancel()
		return wsjson.Write(wctx, conn, v) == nil
	}
	ticker := time.NewTicker(frameInterval)
	defer ticker.Stop()
	last := time.Now()
	for {
		select {
		case m, ok := <-msgs:
			if !ok {
				return
			}
			out, errText := ses.handle(m)
			if errText != "" && !send(errorMsg{Type: "error", Message: errText}) {
				return
			}
			for _, v := range out {
				if !send(v) {
					return
				}
			}
			last = time.Now()
		case now := <-ticker.C:
			dt := now.Sub(last).Seconds()
			last = now
			if f, ok := ses.advance(dt); ok && !send(f) {
				return
			}
		}
	}
}

// session is the state of one live run.
type session struct {
	file     scenario.File // as started
	player   *scenario.Player
	playing  bool
	speed    float64
	carry    float64 // fractional ticks owed
	frames   int
	nActions int // actions already sent to the client
}

// handle applies a client message and returns what to send back.
func (ses *session) handle(m clientMsg) (out []any, errText string) {
	switch m.Type {
	case "start":
		if m.Project == nil {
			return nil, "start needs a project"
		}
		p, err := scenario.NewPlayer(*m.Project)
		if err != nil {
			return nil, err.Error()
		}
		ses.file, ses.player, ses.playing, ses.carry, ses.nActions = *m.Project, p, true, 0, -1
		st := started{Type: "started", Mode: p.Mode, Seed: m.Project.Run.Seed, Cars: p.Cars()}
		for i, g := range p.Groups {
			c := g.Config
			st.Floors, st.FloorHeight = max(st.Floors, c.Floors), c.FloorHeight
			st.Zones = append(st.Zones, zoneInfo{Name: p.Names[i], Cars: c.Cars, Capacity: c.CarCapacity,
				Lowest: max(2, c.LowestServed), Top: c.Floors})
		}
		out = append(out, st)
	case "play":
		ses.playing = ses.player != nil && !ses.player.Finished()
	case "pause":
		ses.playing = false
	case "speed":
		if m.Value <= 0 || m.Value > maxSpeed {
			return nil, "speed must be between 0 and 1000"
		}
		ses.speed = m.Value
	case "step":
		if ses.player == nil || ses.player.Finished() {
			return nil, ""
		}
		ses.playing = false
		ses.player.Step()
	case "action":
		if ses.player == nil {
			return nil, "start a run first"
		}
		if err := ses.player.Do(m.Kind, m.Car); err != nil {
			return nil, err.Error()
		}
	case "project":
		if ses.player == nil || m.Project == nil {
			return nil, ""
		}
		if err := ses.player.SetCompliance(m.Project.Compliance); err != nil {
			return nil, err.Error()
		}
		ses.file.Compliance = m.Project.Compliance // what a capture saves
	case "capture":
		if ses.player == nil {
			return nil, "start a run first"
		}
		f := ses.file
		f.Run.Actions = ses.player.Actions()
		return []any{capture{Type: "capture", Ticks: ses.player.Tick(), Project: f}}, ""
	default:
		return nil, "unknown message " + m.Type
	}
	if ses.player == nil {
		return out, ""
	}
	return append(out, ses.frame(true)), ""
}

// advance runs the simulation for dt real seconds at the current speed and
// returns a frame if anything changed.
func (ses *session) advance(dt float64) (frame, bool) {
	if ses.player == nil || !ses.playing {
		return frame{}, false
	}
	dt = min(dt, 0.25) // after a stall, don't jump ahead
	ses.carry += dt * ses.speed / sim.TickSeconds
	n := int(ses.carry)
	ses.carry -= float64(n)
	for range n {
		if ses.player.Finished() {
			break
		}
		ses.player.Step()
	}
	if ses.player.Finished() {
		ses.playing = false
		return ses.frame(true), true
	}
	ses.frames++
	return ses.frame(ses.frames%metricsEvery == 0), true
}

func (ses *session) frame(withMetrics bool) frame {
	p := ses.player
	tick := p.Tick()
	f := frame{
		Type: "frame", Tick: tick, Seconds: float64(tick) * sim.TickSeconds,
		Playing: ses.playing, Speed: ses.speed, Finished: p.Finished(), Recall: p.RecallFloor(),
		StandbyCars: p.StandbyCars(),
	}
	if f.Fire, f.Staging = p.FireShown(); f.Fire > 0 {
		f.FireCars = p.FireCars()
	}
	f.FireService = p.FireServiceCars()
	if out, standby := p.PowerOut(); standby {
		f.Power = "standby"
	} else if out {
		f.Power = "out"
	}
	floors := 0
	for i := range p.Cars() {
		c, zone, s := p.Car(i)
		floors = max(floors, s.Building.Floors)
		f.Cars = append(f.Cars, carFrame{
			ID: i, Zone: zone, Position: c.Position, Floor: c.Floor, Target: c.Target, State: c.State.String(),
			Direction: int(c.Direction), Doors: c.DoorFraction(s.Config), Load: len(c.Riders),
			OutOfService: c.OutOfService, Stuck: c.State == sim.Halted, Armed: c.StickArmed, Recalled: c.Recalled,
			NoPower: c.WaitingForPower(), PhaseII: c.PhaseII,
		})
	}
	f.Waiting = make([][2]int, floors)
	for fl := 1; fl <= floors; fl++ {
		up, down := p.WaitingAt(fl)
		f.Waiting[fl-1] = [2]int{up, down}
	}
	if withMetrics {
		l := p.LiveMetrics()
		f.Live = &l
		f.Emergency = p.Emergency()
	}
	if acts := p.Actions(); len(acts) != ses.nActions {
		ses.nActions = len(acts)
		if acts == nil {
			acts = []scenario.Action{}
		}
		f.Actions = &acts
	}
	return f
}
