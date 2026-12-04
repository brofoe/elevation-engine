package compliance

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/energy"
	"github.com/brofoe/elevation-engine/sim"
	"github.com/brofoe/elevation-engine/study"
)

// FactInfo describes a fact rules can read.
type FactInfo struct {
	Label    string `json:"label"`
	Unit     string `json:"unit,omitempty"`
	YesNo    bool   `json:"yesNo,omitempty"`    // 1 = yes, 0 = no
	Declared bool   `json:"declared,omitempty"` // entered by the architect, not measured
	Short    string `json:"short,omitempty"`    // short label for a declared fact's UI control
	Whole    bool   `json:"whole,omitempty"`    // a count: whole numbers only
}

// Catalog lists every fact. Rule files may only name facts listed here.
var Catalog = map[string]FactInfo{
	// From the design.
	"floors":          {Label: "floors including the lobby"},
	"topFloorHeightM": {Label: "top occupied floor height above the fire service access level", Unit: "m"},
	"cars":            {Label: "cars in the group"},
	"ratedLoadKg":     {Label: "rated load of each car", Unit: "kg"},
	"carWidthMm":      {Label: "car interior width", Unit: "mm"},
	"carDepthMm":      {Label: "car interior depth", Unit: "mm"},
	"doorWidthMm":     {Label: "car door clear width", Unit: "mm"},
	"carAreaM2":       {Label: "car floor area", Unit: "m²"},
	"carAreaMaxM2":    {Label: "largest car floor area allowed for the rated load", Unit: "m²"},
	"intervalS":       {Label: "up-peak interval", Unit: "s"},
	"hc5Pct":          {Label: "5-minute handling capacity", Unit: "%"},
	"targetIntervalS": {Label: "target interval", Unit: "s"},
	"targetHC5Pct":    {Label: "target handling capacity", Unit: "%"},

	// The car firefighters use: the group's cars unless a separate one is entered.
	"fireCarLoadKg":      {Label: "fire service car rated load", Unit: "kg"},
	"fireCarWidthMm":     {Label: "fire service car interior width", Unit: "mm"},
	"fireCarDepthMm":     {Label: "fire service car interior depth", Unit: "mm"},
	"fireCarDoorMm":      {Label: "fire service car door clear width", Unit: "mm"},
	"fireCarLongSideMm":  {Label: "fire service car interior long side", Unit: "mm"},
	"fireCarShortSideMm": {Label: "fire service car interior short side", Unit: "mm"},
	"fireCarTravelS":     {Label: "fire service car run from the lobby to the top floor, doors closed to arrival", Unit: "s"},
	"fireCarCount":       {Label: "number of fire service cars"},
	"fireCarAreaM2":      {Label: "fire service car floor area", Unit: "m²"},
	"fireCarAreaMaxM2":   {Label: "largest fire service car floor area allowed for its rated load", Unit: "m²"},
	"fireCarsRequired":   {Label: "fire service cars required (two, or every elevator if fewer)"},
	"fireCarAllFloors":   {Label: "the fire service cars serve every floor", YesNo: true},
	"groupFireCars":      {Label: "fire service cars that are cars of the passenger group (none when separate fire service cars are provided)"},

	// The car with the longest interior (group or separate fire service car).
	"stretcherLongSideMm":  {Label: "longest car interior, long side", Unit: "mm"},
	"stretcherShortSideMm": {Label: "longest car interior, short side", Unit: "mm"},

	// Core layout.
	"carsPerHoistwayAllowed": {Label: "cars allowed in one hoistway (at most four, and at least two hoistways for a group of four or more)"},
	"blindHoistwayM":         {Label: "longest hoistway run between landing doors", Unit: "m"},

	// From the safety simulations.
	"oneCarOutIntervalS":    {Label: "simulated interval with one car out of service", Unit: "s"},
	"oneCarOutDeliveredPct": {Label: "share of the target demand carried with one car out of service", Unit: "%"},
	"evacuationMin":         {Label: "simulated time to evacuate everyone by elevator, fire floor first, with the fire service cars held for firefighters", Unit: "min"},
	"evacuationStandbyMin":  {Label: "simulated time to evacuate everyone by elevator on standby power, fire floor first, with only the declared cars of each group running and the fire service cars among them held for firefighters", Unit: "min"},

	// Declared by the architect.
	"evacuationTargetMin":         {Label: "evacuation time target agreed with the fire engineer", Unit: "min", Declared: true, Short: "Evacuation time target"},
	"standbyPower":                {Label: "standby power serves the elevators", YesNo: true, Declared: true, Short: "Standby power for the elevators"},
	"standbyCars":                 {Label: "cars of each group that standby power runs at once", Unit: "cars", Declared: true, Short: "Cars on standby power at once", Whole: true},
	"fireServiceOperation":        {Label: "Phase I recall and Phase II firefighter operation specified on every car, with designated and alternate recall levels", YesNo: true, Declared: true, Short: "Phase I and II fire service operation"},
	"recallDetectors":             {Label: "smoke detection in elevator lobbies, machine rooms and hoistways initiates recall", YesNo: true, Declared: true, Short: "Smoke detectors trigger recall"},
	"fireServiceLobby":            {Label: "enclosed fire service elevator lobby next to an exit stair on every floor", YesNo: true, Declared: true, Short: "Enclosed fire service elevator lobby"},
	"hoistwayProtection":          {Label: "hoistway openings protected (enclosed lobby, extra rated doors or pressurization)", YesNo: true, Declared: true, Short: "Hoistway openings protected"},
	"extraExitStair":              {Label: "additional exit stairway provided", YesNo: true, Declared: true, Short: "Additional exit stairway"},
	"occupantEvacuationElevators": {Label: "passenger elevators are occupant evacuation elevators", YesNo: true, Declared: true, Short: "Occupant evacuation elevators"},
	"accessibleControls":          {Label: "accessible car controls, hall buttons and signals specified", YesNo: true, Declared: true, Short: "Accessible controls and signals"},
	"firefightingLobby":           {Label: "firefighters lift is in a firefighting shaft with a protected lobby", YesNo: true, Declared: true, Short: "Firefighting shaft with protected lobby"},
	"landingDoorsFireRated":       {Label: "landing doors have the required fire resistance", YesNo: true, Declared: true, Short: "Fire-rated landing doors"},
	"carsPerHoistway":             {Label: "most passenger cars in any one hoistway enclosure", Unit: "cars", Declared: true, Short: "Most cars in one hoistway", Whole: true},
	"waterProtection":             {Label: "the fire service elevator hoistway is protected from firefighting and sprinkler water (drainage, sealed lobby or protected equipment)", YesNo: true, Declared: true, Short: "Hoistway water protection"},
	"stretcherRequired":           {Label: "national rules require a stretcher-size firefighters lift", YesNo: true, Declared: true, Short: "National rules require a stretcher lift"},
	"emergencyDoors":              {Label: "the express hoistways have emergency doors at most 11 m apart (or an accepted alternative such as car-to-car rescue)", YesNo: true, Declared: true, Short: "Emergency doors in express hoistways"},
}

// DeclaredFacts returns the names of facts the architect can declare.
func DeclaredFacts() []string {
	var out []string
	for name, info := range Catalog {
		if info.Declared {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// Declarable returns the facts the architect can declare that code's rules
// (and the design guidance) read, in the order the rules first use them.
func Declarable(code string) ([]string, error) {
	set, err := LoadRules(code)
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	add := func(name string) {
		if name != "" && Catalog[name].Declared && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, r := range set.Rules {
		for _, c := range append(append([]Cond(nil), r.When...), r.Require...) {
			add(c.Fact)
			add(c.ValueFact)
		}
	}
	return out, nil
}

// Relevant returns the facts the architect can declare that matter for
// this building under p.Code, in rule order: those read by a rule whose
// conditions for applying hold, or depend on a declaration. A 30 m
// building isn't asked about the extra exit stair a 128 m one needs, and
// a single group isn't asked about express hoistways.
func Relevant(p Project, plan design.Plan, c design.Criteria) ([]string, error) {
	set, err := LoadRules(p.Code)
	if err != nil {
		return nil, err
	}
	f := BuildFacts(p, plan, c, study.Safety{})
	for name := range p.Declared { // the answers don't decide relevance
		delete(f.Values, name)
	}
	var out []string
	seen := map[string]bool{}
	add := func(name string) {
		if name != "" && Catalog[name].Declared && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, r := range set.Rules {
		applies := true
		for _, w := range r.When {
			if res := evalCond(w, f); res.known && !res.ok {
				applies = false
			}
		}
		if !applies {
			continue
		}
		for _, cond := range append(append([]Cond(nil), r.When...), r.Require...) {
			add(cond.Fact)
			add(cond.ValueFact)
		}
	}
	return out, nil
}

// CarSize is a car's interior and door. Zero values mean "not entered".
type CarSize struct {
	WidthMm int `json:"widthMm"` // side to side
	DepthMm int `json:"depthMm"` // front to back
	DoorMm  int `json:"doorMm"`  // door clear width
}

// FireCar is a separately specified fire service car, outside the traffic
// group (e.g. a deep stretcher car). Count identical cars may be provided.
type FireCar struct {
	Count       int     `json:"count,omitempty"` // identical cars; 0 means 1
	RatedLoadKg int     `json:"ratedLoadKg"`
	Speed       float64 `json:"speed"` // m/s; 0 means the group's speed
	Size        CarSize `json:"size"`
}

// Cars returns the number of separate fire service cars (0 for nil).
func (fc *FireCar) Cars() int {
	if fc == nil {
		return 0
	}
	return max(fc.Count, 1)
}

// FirefighterCars returns how many of the passenger group's cars
// firefighters take in a fire: none when separate fire service cars are
// provided; otherwise the code's fire service cars (its rules file: two
// under IBC §3007.1, one firefighters lift per firefighting shaft under
// EN 81-72), never more than the group has. Source: UNVERIFIED.
func FirefighterCars(p Project, groupCars int) int {
	if p.FireServiceCar != nil {
		return 0
	}
	set, err := readRules(p.Code)
	if err != nil || set.FireService == nil {
		return 0
	}
	return min(set.FireService.Cars, groupCars)
}

// Simulate runs the safety scenarios for a project's design (ADR-0027):
// its fire floor and fire service cars, and its standby power.
func Simulate(p Project, plan design.Plan, c design.Criteria, o study.Options) (study.Safety, error) {
	s, err := study.PlanSafety(plan.Results(), c, o, FireFor(p, plan))
	if err != nil {
		return s, err
	}
	SelectStandby(&s, p, plan)
	return s, AddSeparateFireCar(&s, p, plan)
}

// FireFloor returns the project's fire floor: the one entered, else the top
// floor, the worst case for the firefighters' ride. A floor above the top
// (the building was made lower) is the top floor.
func FireFloor(p Project, plan design.Plan) int {
	top := plan.Zones[len(plan.Zones)-1].Floors
	if p.FireFloor > 1 && p.FireFloor < top {
		return p.FireFloor
	}
	return top
}

// FireFor returns the fire the safety scenarios assume (ADR-0027): the
// project's fire floor, and the fire service cars firefighters take from
// the group serving the floor below it.
func FireFor(p Project, plan design.Plan) study.Fire {
	f := study.Fire{Floor: FireFloor(p, plan)}
	zones := plan.Results()
	group := zones[study.FireZone(zones, f)].Cars
	f.Cars = FirefighterCars(p, group)
	if len(p.FireCars) > 0 && f.Cars > 0 {
		f.IDs = fireCarIDs(p.FireCars, f.Cars, group)
	}
	return f
}

// fireCarIDs returns n fire service cars of a group of groupCars, as car
// indices in ascending order: the latest chosen first (chosen are car
// numbers from 1, in the order chosen), then the lowest-numbered others.
func fireCarIDs(chosen []int, n, groupCars int) []int {
	var ids []int
	for i := len(chosen) - 1; i >= 0 && len(ids) < n; i-- {
		if c := chosen[i] - 1; c < groupCars && !slices.Contains(ids, c) {
			ids = append(ids, c)
		}
	}
	for c := 0; len(ids) < n && c < groupCars; c++ {
		if !slices.Contains(ids, c) {
			ids = append(ids, c)
		}
	}
	slices.Sort(ids)
	return ids
}

// StandbyCars returns how many cars of each group standby power runs at
// once: the declared number, or else the fire service cars taken from the
// group (what the code needs on standby power), and at least one. assumed
// is true when it was not declared.
func StandbyCars(p Project, plan design.Plan) (n int, assumed bool) {
	if v, ok := p.Declared["standbyCars"]; ok {
		return int(v), false
	}
	return max(1, FirefighterCars(p, LargestGroup(plan))), true
}

// SelectStandby selects the project's standby power in the power loss
// scenario (ADR-0026), and the fewest cars that would evacuate the
// building within its target (ADR-0027). The scenario holds every supply,
// so this needs no simulation and declarations re-check instantly.
func SelectStandby(s *study.Safety, p Project, plan design.Plan) {
	n, assumed := StandbyCars(p, plan)
	pl := &s.PowerLoss
	pl.Select(n)
	pl.Assumed, pl.Recommended = assumed, 0
	if target, ok := p.Declared["evacuationTargetMin"]; ok {
		for k := 1; k < len(pl.Options); k++ {
			if ev := pl.Options[k].Evacuation; ev.Complete && ev.Minutes100 <= target {
				pl.Recommended = k
				break
			}
		}
	}
}

// AddSeparateFireCar replaces the Phase II figures with those of the
// separate fire service cars, when the project has them: they are idle at
// the lobby when the alarm sounds, and run at their own speed (or the
// high-rise zone's) to the floor below the fire. Their peak demand is added
// to every standby supply, since fire service elevators run on standby
// power (IBC 2021 §3007.8, EN 81-72; UNVERIFIED). Call it after
// SelectStandby, on a copy of any shared Options.
func AddSeparateFireCar(s *study.Safety, p Project, plan design.Plan) error {
	fc := p.FireServiceCar
	if fc == nil {
		return nil
	}
	zones := plan.Results()
	cfg := study.SimConfig(zones[len(zones)-1])
	cfg.LowestServed = 0
	if fc.Speed > 0 {
		cfg.Motion.MaxSpeed = fc.Speed
	}
	cfg.RatedLoadKg = fc.RatedLoadKg
	fr := &s.FireRecall
	ready, up, err := study.FireCarService(cfg, fr.StagingFloor)
	if err != nil {
		return err
	}
	fr.FireCars, fr.FireCarsReady, fr.CrewsUp = max(fc.Count, 1), study.Stat{Mean: ready}, study.Stat{Mean: up}
	fr.WorstCrewsUp, fr.PhaseIIRide = up, up-ready
	fr.PhaseIIComplete, fr.SeparateFireCar = up < float64(30*60), true

	pl := &s.PowerLoss
	rise := float64(cfg.Floors-1) * cfg.FloorHeight
	pl.FireCarKW = float64(fc.Cars()) * energy.DefaultModel().PeakKW(sim.PlanTrip(rise, cfg.Motion), float64(fc.RatedLoadKg))
	for k := 1; k < len(pl.Options); k++ {
		pl.Options[k].PowerKW += pl.FireCarKW
	}
	pl.Select(pl.StandbyCars)
	return nil
}

// LargestGroup returns the most cars in any zone.
func LargestGroup(plan design.Plan) int {
	n := 0
	for _, z := range plan.Zones {
		n = max(n, z.Cars)
	}
	return n
}

// Project is what the architect provides beyond the sizing inputs.
type Project struct {
	Code           string             `json:"code"`                     // ASME or EN
	Car            CarSize            `json:"car"`                      // zero fields assumed from the rated load
	FireServiceCar *FireCar           `json:"fireServiceCar,omitempty"` // nil: the group's cars are the fire service cars
	Declared       map[string]float64 `json:"declared,omitempty"`       // yes = 1, no = 0
	// FireFloor is the floor the fire scenarios put the fire on (ADR-0027);
	// 0 means the top floor.
	FireFloor int `json:"fireFloor,omitempty"`
	// FireCars are the group's cars the architect chose as its fire service
	// cars (ADR-0033), numbered from 1 in the group serving the floor below
	// the fire, in the order chosen: the latest choices win. Empty: the
	// first cars.
	FireCars []int `json:"fireCars,omitempty"`
}

// TypicalCarSize returns the interior and door of a typical car for a rated
// load, used when the architect has not entered the car size.
//
// Source: ISO 4190-1 standard car sizes, from memory. Status: UNVERIFIED.
func TypicalCarSize(ratedLoadKg int) CarSize {
	table := []struct {
		load int
		size CarSize
	}{
		{630, CarSize{1100, 1400, 800}},
		{800, CarSize{1350, 1400, 800}},
		{1000, CarSize{1600, 1400, 900}},
		{1250, CarSize{2000, 1400, 1100}},
		{1600, CarSize{2100, 1600, 1100}},
	}
	best := table[0].size
	for _, row := range table {
		if ratedLoadKg >= row.load {
			best = row.size
		}
	}
	return best
}

// AccessibleLoads returns the rated loads, from loads, whose typical car
// (TypicalCarSize) passes every rule of the code that reads only the car's
// interior and door: the accessibility minimums. The recommender uses it
// so it never proposes a car the checklist would fail (under ASME, the
// typical 1,000 kg car is narrower than the ADA side-door minimum). If no
// load passes, loads is returned unchanged.
func AccessibleLoads(code string, loads []int) ([]int, error) {
	set, err := LoadRules(code)
	if err != nil {
		return nil, err
	}
	carOnly := map[string]bool{"carWidthMm": true, "carDepthMm": true, "doorWidthMm": true}
	var out []int
	for _, load := range loads {
		c := TypicalCarSize(load)
		f := Facts{Values: map[string]float64{
			"carWidthMm": float64(c.WidthMm), "carDepthMm": float64(c.DepthMm), "doorWidthMm": float64(c.DoorMm)}}
		ok := true
		for _, r := range set.Rules {
			reads := len(r.When) == 0
			for _, cond := range r.Require {
				reads = reads && carOnly[cond.Fact] && cond.ValueFact == ""
			}
			if reads && evalRule(r, f).Status == Fail {
				ok = false
			}
		}
		if ok {
			out = append(out, load)
		}
	}
	if len(out) == 0 {
		return loads, nil
	}
	return out, nil
}

// MaxCarAreaM2 returns the largest car floor area allowed for a passenger
// car of the rated load, so that a full car cannot be overloaded by
// people. The limit is what stops an architect drawing a car larger than
// its rating.
//
// EN 81-20:2020 §5.4.2.1 Table 6 (interpolated, plus 0.16 m² per 100 kg
// above 2,500 kg). ASME A17.1-2019 §2.16.1.1 for cars up to 50 ft² (about
// 2,270 kg): W = 0.667 A² + 66.7 A (W in lb, A in ft²), which agrees with
// EN within about 1% at 2,500 and 3,500 lb; larger ASME cars use the EN
// table because the A17.1 formula for them is not encoded. The code's
// rules file chooses the method (RuleSet.CarArea). Source: from memory.
// Status: UNVERIFIED.
func MaxCarAreaM2(code string, ratedLoadKg int) float64 {
	set, _ := readRules(code)
	if w := float64(ratedLoadKg) * 2.20462262; set.CarArea == CarAreaASME && w <= 0.667*50*50+66.7*50 {
		a := (-66.7 + math.Sqrt(66.7*66.7+4*0.667*w)) / (2 * 0.667) // ft²
		return a * 0.09290304
	}
	table := [][2]float64{
		{100, 0.37}, {180, 0.58}, {225, 0.70}, {300, 0.90}, {375, 1.10}, {400, 1.17},
		{450, 1.30}, {525, 1.45}, {600, 1.60}, {630, 1.66}, {675, 1.75}, {750, 1.90},
		{800, 2.00}, {825, 2.05}, {900, 2.20}, {975, 2.35}, {1000, 2.40}, {1050, 2.50},
		{1125, 2.65}, {1200, 2.80}, {1250, 2.90}, {1275, 2.95}, {1350, 3.10},
		{1425, 3.25}, {1500, 3.40}, {1600, 3.56}, {2000, 4.20}, {2500, 5.00},
	}
	kg := float64(ratedLoadKg)
	if kg <= table[0][0] {
		return table[0][1]
	}
	for i := 1; i < len(table); i++ {
		if kg <= table[i][0] {
			lo, hi := table[i-1], table[i]
			return lo[1] + (hi[1]-lo[1])*(kg-lo[0])/(hi[0]-lo[0])
		}
	}
	return 5.00 + 0.16*(kg-2500)/100
}

// Validate checks the project's code and declarations.
func (p Project) Validate() error {
	if !slices.Contains(Codes, p.Code) {
		return fmt.Errorf("unknown code %q (choose %s)", p.Code, CodeChoices())
	}
	for name, v := range p.Declared {
		info, ok := Catalog[name]
		if !ok || !info.Declared {
			return fmt.Errorf("cannot declare %q; declarable facts are %s", name, strings.Join(DeclaredFacts(), ", "))
		}
		if info.YesNo && v != 0 && v != 1 {
			return fmt.Errorf("%s must be yes or no", name)
		}
		if !info.YesNo && !(v > 0 && v < 1e6) {
			return fmt.Errorf("%s must be a positive number", name)
		}
		if info.Whole && v != math.Trunc(v) {
			return fmt.Errorf("%s must be a whole number", name)
		}
	}
	if fc := p.FireServiceCar; fc != nil && (fc.RatedLoadKg <= 0 || fc.Speed < 0 || fc.Count < 0 || fc.Count > 8) {
		return fmt.Errorf("fire service car needs a positive rated load, a non-negative speed and 1 to 8 cars")
	}
	if p.FireFloor < 0 || p.FireFloor == 1 {
		return fmt.Errorf("the fire floor must be above the lobby, got %d", p.FireFloor)
	}
	for i, c := range p.FireCars {
		if c < 1 || c > design.MaxCarsPerGroup || slices.Contains(p.FireCars[:i], c) {
			return fmt.Errorf("fire service cars must be distinct car numbers from 1 to %d, got %v", design.MaxCarsPerGroup, p.FireCars)
		}
	}
	return nil
}

// BuildFacts gathers the facts rules read from the design, the safety
// simulations and the architect's declarations. In a zoned building each
// fact takes the zone that is worst for the rules reading it, so a rule
// passes only if every zone does (ADR-0011).
func BuildFacts(p Project, plan design.Plan, c design.Criteria, s study.Safety) Facts {
	f := Facts{Values: map[string]float64{}, Assumed: map[string]bool{}}
	set := func(name string, v float64) { f.Values[name] = v }
	// from names the zone a worst-case fact comes from, in a zoned building.
	zones := plan.Results()
	// differ reports whether the zones differ in v; a fact shared by every
	// zone names none.
	differ := func(v func(design.Result) float64) bool {
		for _, r := range zones {
			if v(r) != v(zones[0]) {
				return true
			}
		}
		return false
	}
	loadsDiffer := differ(func(r design.Result) float64 { return float64(r.RatedLoadKg) })
	carsDiffer := differ(func(r design.Result) float64 { return float64(r.Cars) })
	from := func(zone int, names ...string) {
		if !plan.Zoned() {
			return
		}
		if f.Zone == nil {
			f.Zone = map[string]string{}
		}
		for _, n := range names {
			f.Zone[n] = plan.Zones[zone].Name
		}
	}
	high := zones[len(zones)-1]
	top := high.Floors

	set("floors", float64(top))
	// Assumes the fire service access level is the main lobby (floor 1).
	set("topFloorHeightM", float64(top-1)*high.FloorHeight)
	set("targetIntervalS", c.MaxInterval)
	set("targetHC5Pct", c.MinHC5Percent)

	// Capacity and layout: the worst zone. One entered car size applies to
	// every zone; blank sizes are typical for each zone's rated load.
	cars, total, minCars, smallest := 0, 0, math.MaxInt, math.MaxInt
	interval, hc5, areaRatio, blind := 0.0, math.Inf(1), -1.0, 0.0
	var car CarSize
	var assumed []string
	for i, r := range zones {
		total += r.Cars
		if r.Cars > cars {
			cars = r.Cars
			if carsDiffer {
				from(i, "cars")
			}
		}
		if r.Cars < minCars {
			minCars = r.Cars
			if carsDiffer {
				from(i, "fireCarCount")
			}
		}
		if r.Interval > interval {
			interval = r.Interval
			from(i, "intervalS")
		}
		if r.HC5Percent < hc5 {
			hc5 = r.HC5Percent
			from(i, "hc5Pct")
		}
		size, as := fillSize(p.Car, r.RatedLoadKg)
		if r.RatedLoadKg < smallest { // the smallest car is the hardest to make accessible
			smallest, car, assumed = r.RatedLoadKg, size, as
			if loadsDiffer {
				from(i, "ratedLoadKg", "carWidthMm", "carDepthMm", "doorWidthMm")
			}
		}
		limit := MaxCarAreaM2(p.Code, r.RatedLoadKg)
		if area := float64(size.WidthMm*size.DepthMm) / 1e6; area/limit > areaRatio {
			areaRatio = area / limit
			set("carAreaM2", area)
			set("carAreaMaxM2", limit)
			if loadsDiffer {
				from(i, "carAreaM2", "carAreaMaxM2")
			}
		}
		// Landing doors are at the lobby and every served floor, so an
		// express zone is one run from the lobby to the zone's first floor.
		if run := float64(max(1, r.LowestServed-1)) * r.FloorHeight; run > blind {
			blind = run
			from(i, "blindHoistwayM")
		}
	}
	set("cars", float64(cars))
	set("ratedLoadKg", float64(smallest))
	set("intervalS", interval)
	set("hc5Pct", hc5)
	set("blindHoistwayM", blind)
	set("carWidthMm", float64(car.WidthMm))
	set("carDepthMm", float64(car.DepthMm))
	set("doorWidthMm", float64(car.DoorMm))
	for _, name := range assumed {
		f.Assumed[map[string]string{"width": "carWidthMm", "depth": "carDepthMm", "door": "doorWidthMm"}[name]] = true
		if name == "width" {
			f.Assumed["carAreaM2"] = true
		}
	}

	// Fire service cars: the separate ones, or else the group's (when
	// zoned, the smallest car, and the high-rise zone's speed for the run
	// to the top).
	fireLoad, fireSpeed, fireSize, fireAssumed := smallest, high.Speed, car, assumed
	if fc := p.FireServiceCar; fc != nil {
		fireLoad = fc.RatedLoadKg
		if fc.Speed > 0 {
			fireSpeed = fc.Speed
		}
		fireSize, fireAssumed = fillSize(fc.Size, fc.RatedLoadKg)
	}
	set("fireCarLoadKg", float64(fireLoad))
	set("fireCarWidthMm", float64(fireSize.WidthMm))
	set("fireCarDepthMm", float64(fireSize.DepthMm))
	set("fireCarDoorMm", float64(fireSize.DoorMm))
	set("fireCarAreaM2", float64(fireSize.WidthMm*fireSize.DepthMm)/1e6)
	set("fireCarAreaMaxM2", MaxCarAreaM2(p.Code, fireLoad))
	set("fireCarLongSideMm", float64(max(fireSize.WidthMm, fireSize.DepthMm)))
	set("fireCarShortSideMm", float64(min(fireSize.WidthMm, fireSize.DepthMm)))
	for _, name := range fireAssumed {
		switch name {
		case "width", "depth":
			for _, n := range []string{"fireCarWidthMm", "fireCarDepthMm", "fireCarLongSideMm", "fireCarShortSideMm", "fireCarAreaM2"} {
				f.Assumed[n] = true
			}
		case "door":
			f.Assumed["fireCarDoorMm"] = true
		}
	}
	// IBC §3007.1: two fire service access elevators, or every elevator if
	// fewer, serving every floor. Separate fire service cars serve every
	// floor. A zoned group's cars serve only their zone, so each zone
	// counts its own (the fewest is what is provided) and the every-floor
	// fact is no.
	set("fireCarCount", float64(minCars))
	set("fireCarAllFloors", b2f(!plan.Zoned()))
	if p.FireServiceCar != nil {
		set("fireCarCount", float64(p.FireServiceCar.Cars()))
		set("fireCarAllFloors", 1)
		delete(f.Zone, "fireCarCount")
	}
	set("fireCarsRequired", float64(min(2, total+p.FireServiceCar.Cars())))

	// IBC §3002.4 asks for any one car that takes a stretcher: the car with
	// the longest interior.
	strLong, strShort, strAssumed := 0, 0, false
	for _, r := range zones {
		size, as := fillSize(p.Car, r.RatedLoadKg)
		if l := max(size.WidthMm, size.DepthMm); l > strLong {
			strLong, strShort, strAssumed = l, min(size.WidthMm, size.DepthMm), len(as) > 0
		}
	}
	if fl := max(fireSize.WidthMm, fireSize.DepthMm); p.FireServiceCar != nil && fl > strLong {
		strLong, strShort, strAssumed = fl, min(fireSize.WidthMm, fireSize.DepthMm), len(fireAssumed) > 0
	}
	set("stretcherLongSideMm", float64(strLong))
	set("stretcherShortSideMm", float64(strShort))
	if strAssumed {
		f.Assumed["stretcherLongSideMm"], f.Assumed["stretcherShortSideMm"] = true, true
	}

	// IBC §3002.2: four or more cars serving the same floors need at least
	// two hoistways, with at most four cars in any one. With zones, the
	// strictest zone of four or more sets the limit.
	allowed := 4
	for i, r := range zones {
		if r.Cars >= 4 && r.Cars-1 < allowed {
			allowed = r.Cars - 1
			if carsDiffer {
				from(i, "carsPerHoistwayAllowed")
			}
		}
	}
	set("carsPerHoistwayAllowed", float64(allowed))

	rise := float64(top-1) * high.FloorHeight
	limits := sim.MotionLimits{MaxSpeed: fireSpeed, MaxAccel: high.MaxAccel, MaxJerk: high.MaxJerk}
	set("fireCarTravelS", high.StartDelay+sim.PlanTrip(rise, limits).Duration)

	if out := s.OneCarOut; out.Requirement != nil {
		set("oneCarOutIntervalS", out.Requirement.Interval.Mean)
		set("oneCarOutDeliveredPct", out.DeliveredPercent)
	} else if out.CarsInService == 0 && !out.Pass {
		set("oneCarOutDeliveredPct", 0)
	}
	for i, z := range plan.Zones {
		if s.OneCarOut.Zone != "" && z.Name == s.OneCarOut.Zone {
			from(i, "oneCarOutIntervalS", "oneCarOutDeliveredPct")
		}
	}
	// The evacuation holds the project's fire service cars for firefighters;
	// with separate fire service cars (or a remedy adding them) every car
	// of the group carries occupants.
	ev := s.Evacuation
	if FireFor(p, plan).Cars == 0 && s.EvacuationAllCars.People > 0 {
		ev = s.EvacuationAllCars
	}
	if ev.People > 0 {
		set("evacuationMin", ev.Minutes100) // the time limit if it never finished
	}
	set("groupFireCars", float64(FirefighterCars(p, LargestGroup(plan))))
	// Only for declared standby cars, read from the scenario's supplies, so
	// a remedy that changes the declaration re-checks without simulating.
	if n, assumed := StandbyCars(p, plan); !assumed && len(s.PowerLoss.Options) > 0 {
		set("evacuationStandbyMin", s.PowerLoss.Options[min(n, len(s.PowerLoss.Options)-1)].Evacuation.Minutes100)
	}

	for name, v := range p.Declared {
		set(name, v)
	}
	return f
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// fillSize completes a car size from the typical size for its rated load and
// names the parts that were assumed.
func fillSize(c CarSize, ratedLoadKg int) (CarSize, []string) {
	typical := TypicalCarSize(ratedLoadKg)
	var assumed []string
	if c.WidthMm <= 0 || c.DepthMm <= 0 {
		c.WidthMm, c.DepthMm = typical.WidthMm, typical.DepthMm
		assumed = append(assumed, "width", "depth")
	}
	if c.DoorMm <= 0 {
		c.DoorMm = typical.DoorMm
		assumed = append(assumed, "door")
	}
	return c, assumed
}

// Assessment is everything the architect needs to judge one design: its
// sizing, safety simulations and the code checklist.
type Assessment struct {
	Design    design.Plan     `json:"design"`
	Criteria  design.Criteria `json:"criteria"`
	Project   Project         `json:"project"`
	Safety    study.Safety    `json:"safety"`
	Facts     Facts           `json:"facts"`
	Checklist Checklist       `json:"checklist"`
	Options   CarOptions      `json:"options"` // the cars the checklist's remedies apply
}

// Assess builds the facts for a design and evaluates the project's code.
// Failed items list the remedies (CarOptions) that would make them pass.
func Assess(p Project, d design.Plan, c design.Criteria, s study.Safety) (Assessment, error) {
	if err := p.Validate(); err != nil {
		return Assessment{}, err
	}
	set, err := LoadRules(p.Code)
	if err != nil {
		return Assessment{}, err
	}
	o, err := Options(p, d)
	if err != nil {
		return Assessment{}, err
	}
	f := BuildFacts(p, d, c, s)
	cl := Evaluate(set, f)
	addRemedies(&cl, set, p, d, c, s, o)
	return Assessment{
		Design: d, Criteria: c, Project: p, Safety: s, Facts: f,
		Checklist: cl, Options: o,
	}, nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
