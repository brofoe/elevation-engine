package compliance

import (
	"fmt"
	"sort"
	"strings"

	"elevatorsim/design"
	"elevatorsim/sim"
	"elevatorsim/study"
)

// FactInfo describes a fact rules can read.
type FactInfo struct {
	Label    string `json:"label"`
	Unit     string `json:"unit,omitempty"`
	YesNo    bool   `json:"yesNo,omitempty"`    // 1 = yes, 0 = no
	Declared bool   `json:"declared,omitempty"` // entered by the architect, not measured
	Short    string `json:"short,omitempty"`    // short label for a declared fact's UI control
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
	"fireCarsRequired":   {Label: "fire service cars required (two, or every elevator if fewer)"},

	// The car with the longest interior (group or separate fire service car).
	"stretcherLongSideMm":  {Label: "longest car interior, long side", Unit: "mm"},
	"stretcherShortSideMm": {Label: "longest car interior, short side", Unit: "mm"},

	// From the safety simulations.
	"oneCarOutIntervalS":    {Label: "simulated interval with one car out of service", Unit: "s"},
	"oneCarOutDeliveredPct": {Label: "share of the target demand carried with one car out of service", Unit: "%"},
	"evacuationMin":         {Label: "simulated time to evacuate everyone by elevator (upper floors first)", Unit: "min"},

	// Declared by the architect.
	"evacuationTargetMin":         {Label: "evacuation time target agreed with the fire engineer", Unit: "min", Declared: true, Short: "Evacuation time target"},
	"standbyPower":                {Label: "standby power serves the elevators", YesNo: true, Declared: true, Short: "Standby power for the elevators"},
	"fireServiceOperation":        {Label: "Phase I recall and Phase II firefighter operation specified on every car, with designated and alternate recall levels", YesNo: true, Declared: true, Short: "Phase I and II fire service operation"},
	"recallDetectors":             {Label: "smoke detection in elevator lobbies, machine rooms and hoistways initiates recall", YesNo: true, Declared: true, Short: "Smoke detectors trigger recall"},
	"fireServiceLobby":            {Label: "enclosed fire service elevator lobby next to an exit stair on every floor", YesNo: true, Declared: true, Short: "Enclosed fire service elevator lobby"},
	"hoistwayProtection":          {Label: "hoistway openings protected (enclosed lobby, extra rated doors or pressurization)", YesNo: true, Declared: true, Short: "Hoistway openings protected"},
	"extraExitStair":              {Label: "additional exit stairway provided", YesNo: true, Declared: true, Short: "Additional exit stairway"},
	"occupantEvacuationElevators": {Label: "passenger elevators are occupant evacuation elevators", YesNo: true, Declared: true, Short: "Occupant evacuation elevators"},
	"accessibleControls":          {Label: "accessible car controls, hall buttons and signals specified", YesNo: true, Declared: true, Short: "Accessible controls and signals"},
	"firefightingLobby":           {Label: "firefighters lift is in a firefighting shaft with a protected lobby", YesNo: true, Declared: true, Short: "Firefighting shaft with protected lobby"},
	"landingDoorsFireRated":       {Label: "landing doors have the required fire resistance", YesNo: true, Declared: true, Short: "Fire-rated landing doors"},
	"stretcherRequired":           {Label: "national rules require a stretcher-size firefighters lift", YesNo: true, Declared: true, Short: "National rules require a stretcher lift"},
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

// Project is what the architect provides beyond the sizing inputs.
type Project struct {
	Code           string             `json:"code"`                     // ASME or EN
	Car            CarSize            `json:"car"`                      // zero fields assumed from the rated load
	FireServiceCar *FireCar           `json:"fireServiceCar,omitempty"` // nil: the group's cars are the fire service cars
	Declared       map[string]float64 `json:"declared,omitempty"`       // yes = 1, no = 0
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

// Validate checks the project's code and declarations.
func (p Project) Validate() error {
	if p.Code != ASME && p.Code != EN {
		return fmt.Errorf("unknown code %q (choose %s)", p.Code, strings.Join(Codes, " or "))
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
	}
	if fc := p.FireServiceCar; fc != nil && (fc.RatedLoadKg <= 0 || fc.Speed < 0 || fc.Count < 0 || fc.Count > 8) {
		return fmt.Errorf("fire service car needs a positive rated load, a non-negative speed and 1 to 8 cars")
	}
	return nil
}

// BuildFacts gathers the facts rules read from the design, the safety
// simulations and the architect's declarations.
func BuildFacts(p Project, r design.Result, c design.Criteria, s study.Safety) Facts {
	f := Facts{Values: map[string]float64{}, Assumed: map[string]bool{}}
	set := func(name string, v float64) { f.Values[name] = v }

	set("floors", float64(r.Floors))
	// Assumes the fire service access level is the main lobby (floor 1).
	set("topFloorHeightM", float64(r.Floors-1)*r.FloorHeight)
	set("cars", float64(r.Cars))
	set("ratedLoadKg", float64(r.RatedLoadKg))
	set("intervalS", r.Interval)
	set("hc5Pct", r.HC5Percent)
	set("targetIntervalS", c.MaxInterval)
	set("targetHC5Pct", c.MinHC5Percent)

	car, assumed := fillSize(p.Car, r.RatedLoadKg)
	set("carWidthMm", float64(car.WidthMm))
	set("carDepthMm", float64(car.DepthMm))
	set("doorWidthMm", float64(car.DoorMm))
	for _, name := range assumed {
		f.Assumed[map[string]string{"width": "carWidthMm", "depth": "carDepthMm", "door": "doorWidthMm"}[name]] = true
	}

	fireLoad, fireSpeed, fireSize, fireAssumed := r.RatedLoadKg, r.Speed, car, assumed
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
	set("fireCarLongSideMm", float64(max(fireSize.WidthMm, fireSize.DepthMm)))
	set("fireCarShortSideMm", float64(min(fireSize.WidthMm, fireSize.DepthMm)))
	for _, name := range fireAssumed {
		switch name {
		case "width", "depth":
			for _, n := range []string{"fireCarWidthMm", "fireCarDepthMm", "fireCarLongSideMm", "fireCarShortSideMm"} {
				f.Assumed[n] = true
			}
		case "door":
			f.Assumed["fireCarDoorMm"] = true
		}
	}
	// IBC §3007.1: two fire service access elevators, or every elevator if
	// fewer. With separate fire service cars their count is what's provided;
	// otherwise every group car is a candidate (the load rule checks them).
	set("fireCarCount", float64(r.Cars))
	if p.FireServiceCar != nil {
		set("fireCarCount", float64(p.FireServiceCar.Cars()))
	}
	set("fireCarsRequired", float64(min(2, r.Cars+p.FireServiceCar.Cars())))

	// IBC §3002.4 asks for any one car that takes a stretcher: the car with
	// the longest interior.
	strLong, strShort, strAssumed := max(car.WidthMm, car.DepthMm), min(car.WidthMm, car.DepthMm), len(assumed) > 0
	if fl := max(fireSize.WidthMm, fireSize.DepthMm); p.FireServiceCar != nil && fl > strLong {
		strLong, strShort, strAssumed = fl, min(fireSize.WidthMm, fireSize.DepthMm), len(fireAssumed) > 0
	}
	set("stretcherLongSideMm", float64(strLong))
	set("stretcherShortSideMm", float64(strShort))
	if strAssumed {
		f.Assumed["stretcherLongSideMm"], f.Assumed["stretcherShortSideMm"] = true, true
	}

	rise := float64(r.Floors-1) * r.FloorHeight
	limits := sim.MotionLimits{MaxSpeed: fireSpeed, MaxAccel: r.MaxAccel, MaxJerk: r.MaxJerk}
	set("fireCarTravelS", r.StartDelay+sim.PlanTrip(rise, limits).Duration)

	if out := s.OneCarOut; out.Requirement != nil {
		set("oneCarOutIntervalS", out.Requirement.Interval.Mean)
		set("oneCarOutDeliveredPct", out.DeliveredPercent)
	} else if out.CarsInService == 0 && !out.Pass {
		set("oneCarOutDeliveredPct", 0)
	}
	if ev := s.Evacuation; ev.People > 0 {
		set("evacuationMin", ev.Minutes100) // the time limit if it never finished
	}

	for name, v := range p.Declared {
		set(name, v)
	}
	return f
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
	Design    design.Candidate `json:"design"`
	Criteria  design.Criteria  `json:"criteria"`
	Project   Project          `json:"project"`
	Safety    study.Safety     `json:"safety"`
	Facts     Facts            `json:"facts"`
	Checklist Checklist        `json:"checklist"`
}

// Assess builds the facts for a design and evaluates the project's code.
func Assess(p Project, d design.Candidate, c design.Criteria, s study.Safety) (Assessment, error) {
	if err := p.Validate(); err != nil {
		return Assessment{}, err
	}
	set, err := LoadRules(p.Code)
	if err != nil {
		return Assessment{}, err
	}
	f := BuildFacts(p, d.Result, c, s)
	return Assessment{
		Design: d, Criteria: c, Project: p, Safety: s, Facts: f,
		Checklist: Evaluate(set, f),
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
