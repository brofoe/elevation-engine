package main

import (
	"bytes"
	"testing"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/study"
)

// TestCheckReportGolden locks the safety and compliance report for one
// building under each code family, with short simulations.
func TestCheckReportGolden(t *testing.T) {
	for _, tc := range []struct {
		name               string
		floors, population int
		project            compliance.Project
	}{
		{"check_30floors_1800_asme", 30, 1800, compliance.Project{
			Code:           compliance.ASME,
			FireServiceCar: &compliance.FireCar{RatedLoadKg: 1600, Size: compliance.CarSize{WidthMm: 1400, DepthMm: 2400, DoorMm: 1100}},
			Declared:       map[string]float64{"standbyPower": 1, "fireServiceOperation": 1, "hoistwayProtection": 0, "evacuationTargetMin": 20},
		}},
		{"check_20floors_1200_en81", 20, 1200, compliance.Project{Code: compliance.EN}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := design.DefaultInputs()
			in.Floors, in.Population = tc.floors, tc.population
			crit := design.OfficeCriteria()
			space := design.DefaultSearchSpace()
			space.Loads, _ = compliance.AccessibleLoads(tc.project.Code, space.Loads)
			plan, err := chooseDesign(in, crit, space, false)
			if err != nil {
				t.Fatal(err)
			}
			o := study.Options{Seeds: 4, FirstSeed: 1, WarmupMinutes: 5, Minutes: 15, DrainMinutes: 15}
			s, err := compliance.Simulate(tc.project, plan, crit, o)
			if err != nil {
				t.Fatal(err)
			}
			a, err := compliance.Assess(tc.project, plan, crit, s)
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			printAssessment(&buf, a)
			checkGolden(t, tc.name, buf.Bytes())
		})
	}
}
