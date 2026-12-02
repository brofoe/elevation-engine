package energy

import (
	"fmt"
	"math"
)

// Inputs are the architect's operating and cost assumptions (R3: "Include
// energy use and operating cost"). Costs are in Currency.
type Inputs struct {
	PricePerKWh       float64 `json:"pricePerKWh"`       // electricity tariff
	MaintenancePerCar float64 `json:"maintenancePerCar"` // maintenance contract per car per year
	Currency          string  `json:"currency"`          // shown with costs, e.g. "USD"
	// Regenerative is true when the drives return braking energy to the
	// building instead of burning it in resistors.
	Regenerative bool `json:"regenerative"`
	// TripsPerPerson is elevator trips per person on an operating day
	// (arrive, out and back at lunch, leave).
	TripsPerPerson float64 `json:"tripsPerPerson"`
	DaysPerYear    int     `json:"daysPerYear"` // operating days per year
}

// DefaultInputs are an office's: 4 trips a day on 250 working days, an
// assumed tariff and maintenance contract, and drives without
// regeneration. Status: UNVERIFIED typical values; enter the project's own.
func DefaultInputs() Inputs {
	return Inputs{PricePerKWh: 0.15, MaintenancePerCar: 5000, Currency: "USD", TripsPerPerson: 4, DaysPerYear: 250}
}

// Validate reports the first unusable input.
func (in Inputs) Validate() error {
	switch {
	case in.PricePerKWh < 0 || in.MaintenancePerCar < 0:
		return fmt.Errorf("tariff and maintenance must not be negative")
	case in.TripsPerPerson <= 0 || in.TripsPerPerson > 50:
		return fmt.Errorf("trips per person per day must be between 0 and 50, got %v", in.TripsPerPerson)
	case in.DaysPerYear < 1 || in.DaysPerYear > 366:
		return fmt.Errorf("operating days per year must be 1 to 366, got %d", in.DaysPerYear)
	case len(in.Currency) > 8:
		return fmt.Errorf("currency must be a short code such as USD")
	}
	return nil
}

// DayMix is how an operating day's trips divide among the simulated
// traffic: a quarter like the morning up-peak (arriving), half like the
// lunch peak (out and back) and a quarter like mid-day two-way traffic,
// which also stands in for leaving in the evening (down-peak isn't
// modelled). Keys are "upPeak" and design.Profile IDs. Status: UNVERIFIED.
var DayMix = []struct {
	Traffic string
	Share   float64
}{{"upPeak", 0.25}, {"lunch", 0.5}, {"twoWay", 0.25}}

// Zone is one group's simulated energy per passenger trip, by traffic.
type Zone struct {
	Name       string
	Cars       int
	Population int
	// PerTrip holds Wh drawn per passenger trip by traffic (DayMix keys),
	// with its 95% confidence interval, and the Wh a regenerative drive
	// would return.
	PerTrip map[string]Trip
}

// Trip is the energy of one passenger trip under one traffic.
type Trip struct {
	Wh, CI95, ReturnWh float64
}

// ZoneYear is one group's year.
type ZoneYear struct {
	Name         string  `json:"name"`
	Cars         int     `json:"cars"`
	TripsPerYear float64 `json:"tripsPerYear"` // passenger trips
	WhPerTrip    float64 `json:"whPerTrip"`    // drawn, by the day's mix of traffic
	RunningKWh   float64 `json:"runningKWh"`   // drawn by the drives
	ReturnKWh    float64 `json:"returnKWh"`    // what regenerative drives return
	StandbyKWh   float64 `json:"standbyKWh"`
	TotalKWh     float64 `json:"totalKWh"` // running, less returns if regenerative, plus standby
}

// Year is a design's yearly energy and operating cost.
type Year struct {
	Inputs Inputs     `json:"inputs"`
	Model  Model      `json:"model"`
	Zones  []ZoneYear `json:"zones"`
	// FireServiceCars are separate fire service cars: standby only, as
	// they don't carry the building's traffic.
	FireServiceCars int     `json:"fireServiceCars"`
	FireStandbyKWh  float64 `json:"fireStandbyKWh"`

	Cars       int     `json:"cars"` // every car, fire service cars included
	RunningKWh float64 `json:"runningKWh"`
	// RunningCI95KWh is the 95% confidence interval of RunningKWh from the
	// simulations' spread.
	RunningCI95KWh float64 `json:"runningCi95KWh"`
	ReturnKWh      float64 `json:"returnKWh"`
	StandbyKWh     float64 `json:"standbyKWh"`
	TotalKWh       float64 `json:"totalKWh"`
	KWhPerCar      float64 `json:"kWhPerCar"`

	EnergyCost      float64 `json:"energyCost"`
	MaintenanceCost float64 `json:"maintenanceCost"`
	OperatingCost   float64 `json:"operatingCost"` // energy plus maintenance
}

// hoursPerYear counts standby all year: controllers stay on at night and on
// closed days.
const hoursPerYear = 8760

// Annual scales each zone's simulated trips to a year and prices it.
func Annual(zones []Zone, fireServiceCars int, in Inputs, m Model) Year {
	y := Year{Inputs: in, Model: m, Zones: []ZoneYear{}, FireServiceCars: fireServiceCars}
	standby := func(cars int) float64 { return float64(cars) * m.StandbyW * hoursPerYear / 1000 }
	for _, z := range zones {
		zy := ZoneYear{Name: z.Name, Cars: z.Cars,
			TripsPerYear: float64(z.Population) * in.TripsPerPerson * float64(in.DaysPerYear)}
		var wh, ci, back, share float64
		for _, d := range DayMix {
			if t, ok := z.PerTrip[d.Traffic]; ok {
				wh += d.Share * t.Wh
				ci += d.Share * t.CI95
				back += d.Share * t.ReturnWh
				share += d.Share
			}
		}
		if share > 0 { // a traffic missing from the simulation: mix the rest
			wh, ci, back = wh/share, ci/share, back/share
		}
		zy.WhPerTrip = wh
		zy.RunningKWh = zy.TripsPerYear * wh / 1000
		zy.ReturnKWh = zy.TripsPerYear * back / 1000
		zy.StandbyKWh = standby(z.Cars)
		zy.TotalKWh = zy.RunningKWh + zy.StandbyKWh
		if in.Regenerative {
			zy.TotalKWh -= zy.ReturnKWh
		}
		y.Zones = append(y.Zones, zy)
		y.Cars += z.Cars
		y.RunningKWh += zy.RunningKWh
		y.RunningCI95KWh += zy.TripsPerYear * ci / 1000
		y.ReturnKWh += zy.ReturnKWh
		y.StandbyKWh += zy.StandbyKWh
		y.TotalKWh += zy.TotalKWh
	}
	y.FireStandbyKWh = standby(fireServiceCars)
	y.Cars += fireServiceCars
	y.StandbyKWh += y.FireStandbyKWh
	y.TotalKWh += y.FireStandbyKWh
	if y.Cars > 0 {
		y.KWhPerCar = y.TotalKWh / float64(y.Cars)
	}
	y.EnergyCost = y.TotalKWh * in.PricePerKWh
	y.MaintenanceCost = float64(y.Cars) * in.MaintenancePerCar
	y.OperatingCost = y.EnergyCost + y.MaintenanceCost
	return y
}

// RegenShare is the share of the running energy a regenerative drive
// returns (%).
func (y Year) RegenShare() float64 {
	if y.RunningKWh == 0 {
		return 0
	}
	return math.Round(100 * y.ReturnKWh / y.RunningKWh)
}
