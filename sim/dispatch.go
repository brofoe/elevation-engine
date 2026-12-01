package sim

// Dispatcher decides where idle cars go. Every tick it receives a read-only
// snapshot of the building and returns commands for cars that are Idle
// (stopped with doors closed). See ADR-0005.
type Dispatcher interface {
	Name() string
	Dispatch(v *View) []Command
}

// View is what a dispatcher can see.
type View struct {
	Tick      int
	Floors    int
	Cars      []CarView
	HallCalls []HallCall // landings with waiting passengers, by floor then Up before Down
}

// CarView is a dispatcher's view of one car.
type CarView struct {
	ID         int
	State      State
	Floor      int       // floor the car is at, or last left while moving
	Target     int       // current stop, or 0
	ServiceDir Direction // direction of hall calls it serves at its stop
	Load       int
	Capacity   int
	CarCalls   []int // floors riders have requested, ascending
	InService  bool  // false when out of service or stuck: takes no hall calls
}

// HallCall is a landing with passengers waiting to go in Dir.
type HallCall struct {
	Floor     int
	Dir       Direction
	Waiting   int
	SinceTick int // arrival tick of the longest-waiting passenger
}

// Command sends an Idle car to Floor. On arrival it opens its doors and
// boards passengers going in ServiceDir. ServiceDir None means "no
// particular call", e.g. returning to the lobby to park; the car then
// serves whichever direction has people waiting when its doors open.
type Command struct {
	Car        int
	Floor      int
	ServiceDir Direction
}

// Collective is directional collective control: each car keeps sweeping in
// its direction while riders or unclaimed hall calls lie ahead, stopping at
// each in floor order, then reverses. An empty car takes the nearest
// unclaimed hall call, and with nothing to do returns to the lobby.
type Collective struct{}

func (Collective) Name() string { return "collective" }

type landing struct {
	floor int
	dir   Direction
}

func (Collective) Dispatch(v *View) []Command {
	waiting := map[landing]bool{}
	for _, h := range v.HallCalls {
		waiting[landing{h.Floor, h.Dir}] = true
	}
	claimed := map[landing]bool{} // hall calls a car is already heading to
	for _, c := range v.Cars {
		if c.InService && c.Target != 0 && c.ServiceDir != None {
			claimed[landing{c.Target, c.ServiceDir}] = true
		}
	}
	open := func(f int, d Direction) bool { l := landing{f, d}; return waiting[l] && !claimed[l] }

	var cmds []Command
	for _, c := range v.Cars {
		if c.State != Idle {
			continue
		}
		cmd, ok := collectiveNext(c, v, open)
		if !ok {
			continue
		}
		cmds = append(cmds, cmd)
		if cmd.ServiceDir != None {
			claimed[landing{cmd.Floor, cmd.ServiceDir}] = true
		}
	}
	return cmds
}

func collectiveNext(c CarView, v *View, open func(int, Direction) bool) (Command, bool) {
	if len(c.CarCalls) > 0 {
		dir := c.ServiceDir
		if !anyBeyond(c.CarCalls, c.Floor, dir) {
			dir = -dir
			if dir == None {
				dir = towards(c.Floor, c.CarCalls[0])
			}
		}
		next := nearestBeyond(c.CarCalls, c.Floor, dir)
		// Stop sooner for an unclaimed hall call going our way, unless the
		// car is full (load bypass): stopping would only waste time.
		for f := c.Floor + int(dir); c.InService && c.Load < c.Capacity && f != next; f += int(dir) {
			if open(f, dir) {
				next = f
				break
			}
		}
		svc := dir
		if !c.InService {
			svc = None // delivering riders only
		} else if !anyBeyond(c.CarCalls, next, dir) && !open(next, dir) && open(next, -dir) {
			svc = -dir // last stop of the sweep picks up people going back
		}
		return Command{Car: c.ID, Floor: next, ServiceDir: svc}, true
	}

	if !c.InService {
		return Command{}, false // parked out of service
	}
	best, bestDist := HallCall{}, -1
	for _, h := range v.HallCalls {
		if !open(h.Floor, h.Dir) {
			continue
		}
		if d := abs(h.Floor - c.Floor); bestDist < 0 || d < bestDist {
			best, bestDist = h, d
		}
	}
	if bestDist >= 0 {
		return Command{Car: c.ID, Floor: best.Floor, ServiceDir: best.Dir}, true
	}
	if c.Floor != 1 {
		return Command{Car: c.ID, Floor: 1, ServiceDir: None}, true // park at the lobby
	}
	return Command{}, false
}

// anyBeyond reports whether any floor in calls lies strictly beyond from in
// direction dir.
func anyBeyond(calls []int, from int, dir Direction) bool {
	for _, f := range calls {
		if (f-from)*int(dir) > 0 {
			return true
		}
	}
	return false
}

// nearestBeyond returns the closest floor in calls strictly beyond from in
// direction dir. The caller ensures one exists.
func nearestBeyond(calls []int, from int, dir Direction) int {
	best := 0
	for _, f := range calls {
		if (f-from)*int(dir) > 0 && (best == 0 || abs(f-from) < abs(best-from)) {
			best = f
		}
	}
	return best
}

func towards(from, to int) Direction {
	if to > from {
		return Up
	}
	return Down
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Evacuation dispatches an evacuation by elevator (ADR-0009). Cars carrying
// people behave as under collective control: they sweep down to the lobby,
// picking people up on the way while they have room. An empty car goes to
// the waiting floor at most risk that no other car is already covering: the
// fire floor first, then the floors above it from the bottom up (smoke
// rises), then the remaining floors from the top down. With FireFloor 0 the
// whole building is served from the top down. A floor counts as covered
// once the spare room of the cars heading there is at least the number of
// people waiting, so a crowded floor draws several cars.
//
// Simplified relative to occupant evacuation operation (ASME A17.1 §2.27.11,
// IBC §3008; UNVERIFIED): no floor-by-floor announcements or zoning, and no
// fire floor reassessment during the run.
type Evacuation struct {
	FireFloor int // 0: no fire floor, serve top down
}

func (Evacuation) Name() string { return "evacuation" }

// rank orders floors by risk: lower is served first.
func (e Evacuation) rank(f, floors int) int {
	if e.FireFloor > 0 && f >= e.FireFloor {
		return f - e.FireFloor
	}
	return floors + (floors - f)
}

func (e Evacuation) Dispatch(v *View) []Command {
	waiting := map[landing]int{}
	for _, h := range v.HallCalls {
		waiting[landing{h.Floor, h.Dir}] = h.Waiting
	}
	room := map[landing]int{} // spare places in cars already heading to each call
	for _, c := range v.Cars {
		if c.InService && c.Target != 0 && c.ServiceDir != None {
			room[landing{c.Target, c.ServiceDir}] += c.Capacity - c.Load
		}
	}
	open := func(f int, d Direction) bool { l := landing{f, d}; return waiting[l] > room[l] }

	var cmds []Command
	for _, c := range v.Cars {
		if c.State != Idle {
			continue
		}
		var cmd Command
		ok := false
		if c.InService && len(c.CarCalls) == 0 {
			best, bestRank := HallCall{}, -1
			for _, h := range v.HallCalls {
				if r := e.rank(h.Floor, v.Floors); open(h.Floor, h.Dir) && (bestRank < 0 || r < bestRank) {
					best, bestRank = h, r
				}
			}
			if bestRank >= 0 {
				cmd, ok = Command{Car: c.ID, Floor: best.Floor, ServiceDir: best.Dir}, true
			}
		}
		if !ok {
			cmd, ok = collectiveNext(c, v, open) // riders aboard, or nothing waiting: park
		}
		if !ok {
			continue
		}
		cmds = append(cmds, cmd)
		if cmd.ServiceDir != None {
			room[landing{cmd.Floor, cmd.ServiceDir}] += c.Capacity - c.Load
		}
	}
	return cmds
}
