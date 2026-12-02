package design

import "fmt"

// Profile is a two-way traffic pattern a design is simulated under, besides
// the morning up-peak it is sized for (ADR-0024). Demand is a share of the
// project's up-peak target demand, so it follows the building type's
// targets. Mixes and demands are assumptions from CIBSE Guide D design
// practice for offices. Source: from memory. Status: UNVERIFIED.
type Profile struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Incoming   float64 `json:"incoming"`   // share of trips from the lobby up
	Outgoing   float64 `json:"outgoing"`   // share of trips down to the lobby
	Interfloor float64 `json:"interfloor"` // share of trips between floors above the lobby
	// DemandPercent is the arrival rate as a percentage of the up-peak
	// target demand (Criteria.MinHC5Percent of the population per 5
	// minutes).
	DemandPercent float64 `json:"demandPercent"`
}

// Profiles returns the two-way traffic patterns every design is simulated
// under:
//   - the lunch peak, people leaving and returning at once, as heavy as the
//     morning target (offices often see their busiest traffic at lunch);
//   - mid-day two-way traffic, lighter, with more trips between floors.
func Profiles() []Profile {
	return []Profile{
		{ID: "lunch", Name: "Lunch peak", Incoming: 0.45, Outgoing: 0.45, Interfloor: 0.10, DemandPercent: 100},
		{ID: "twoWay", Name: "Mid-day two-way", Incoming: 0.40, Outgoing: 0.40, Interfloor: 0.20, DemandPercent: 75},
	}
}

// ProfileByID returns the profile with the given ID.
func ProfileByID(id string) (Profile, bool) {
	for _, p := range Profiles() {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

// Per5Min returns the profile's arrivals per 5 minutes for a population
// under criteria c.
func (p Profile) Per5Min(population int, c Criteria) float64 {
	return float64(population) * c.MinHC5Percent / 100 * p.DemandPercent / 100
}

// Mix describes the profile's trips in words: "45% in, 45% out, 10%
// between floors".
func (p Profile) Mix() string {
	return fmt.Sprintf("%.0f%% in, %.0f%% out, %.0f%% between floors", p.Incoming*100, p.Outgoing*100, p.Interfloor*100)
}
