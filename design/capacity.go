package design

// PersonMassKg is the mass per passenger used to convert rated load to
// persons.
//
// Source: EN 81-20, number of passengers = rated load ÷ 75 kg, rounded down
// (e.g. 630 kg → 8, 1000 kg → 13, 1600 kg → 21).
// Status: UNVERIFIED — check against the standard's text before relying on
// it. ASME A17.1 sizes by platform area instead and is not modeled yet.
const PersonMassKg = 75

// Persons returns the passenger capacity of a car with the given rated load.
func Persons(ratedLoadKg int) int {
	return ratedLoadKg / PersonMassKg
}
