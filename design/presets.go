package design

// Preset is a starting building from the library: an illustrative building
// an architect can pick, then edit. Presets vary height and footprint (a
// wide floor plate holds more people per floor than a slim tower).
type Preset struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Floors      int      `json:"floors"`
	FloorHeight float64  `json:"floorHeight"` // m
	Population  int      `json:"population"`
	Criteria    Criteria `json:"criteria"`
}

// Targets by building use. Source: CIBSE Guide D typical design values.
// Status: UNVERIFIED; they are design guidance, not code.
var (
	officeCriteria      = Criteria{MaxInterval: 30, MinHC5Percent: 12}
	residentialCriteria = Criteria{MaxInterval: 50, MinHC5Percent: 7}
	hotelCriteria       = Criteria{MaxInterval: 40, MinHC5Percent: 10}
)

// Presets returns the building library, shortest first.
func Presets() []Preset {
	return []Preset{
		{"midrise-office", "Mid-rise office", "12 floors, about 75 people per floor",
			12, 3.8, 825, officeCriteria},
		{"office-slab-16", "Wide office slab", "16 floors with a large floor plate, about 107 people per floor",
			16, 4.0, 1600, officeCriteria},
		{"office-20", "20-floor office", "Typical speculative office tower, about 63 people per floor",
			20, 3.5, 1200, officeCriteria},
		{"hotel-30", "Hotel tower", "30 floors of guest rooms, about 30 guests per floor",
			30, 3.3, 870, hotelCriteria},
		{"residential-slim-40", "Slim residential tower", "40-floor skinny tower, small floor plate, about 20 residents per floor",
			40, 3.15, 780, residentialCriteria},
		{"office-supertall-60", "Supertall office", "60 floors, about 60 people per floor; too tall for one group (needs zoning)",
			60, 4.0, 3540, officeCriteria},
	}
}
