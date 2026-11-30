package study

import (
	"reflect"
	"testing"

	"elevatorsim/design"
)

func smallValidation(t *testing.T) Validation {
	t.Helper()
	in := design.DefaultInputs()
	in.Floors, in.Population, in.Cars, in.RatedLoadKg, in.Speed = 12, 500, 3, 1000, 2.5
	r, err := design.UpPeak(in)
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Seeds: 6, FirstSeed: 1, WarmupMinutes: 2, Minutes: 10, DrainMinutes: 10}
	v, err := Validate(r, design.OfficeCriteria(), o)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Seeds run on parallel goroutines; results must not depend on scheduling.
func TestValidateIsDeterministic(t *testing.T) {
	a, b := smallValidation(t), smallValidation(t)
	if !reflect.DeepEqual(a, b) {
		t.Error("two identical validations differ")
	}
	if len(a.Capacity.Runs) != 6 {
		t.Errorf("got %d runs, want 6", len(a.Capacity.Runs))
	}
	if reflect.DeepEqual(a.Capacity.Runs[0], a.Capacity.Runs[1]) {
		t.Error("different seeds gave identical runs")
	}
}

func TestSimConfigMatchesDesign(t *testing.T) {
	in := design.DefaultInputs()
	in.Population, in.Cars, in.RatedLoadKg, in.Speed = 800, 4, 1250, 3.5
	r, err := design.UpPeak(in)
	if err != nil {
		t.Fatal(err)
	}
	cfg := SimConfig(r)
	if cfg.Cars != 4 || cfg.CarCapacity != 16 || cfg.Motion.MaxSpeed != 3.5 || cfg.Floors != in.Floors {
		t.Errorf("config %+v does not match design", cfg)
	}
	if cfg.TransferTicks != 12 || cfg.StartDelayTicks != 5 || cfg.DoorOpenTicks != 20 {
		t.Errorf("timings %d/%d/%d ticks, want 12/5/20", cfg.TransferTicks, cfg.StartDelayTicks, cfg.DoorOpenTicks)
	}
}

func TestMeanCI(t *testing.T) {
	s := meanCI([]float64{1, 2, 3, 4})
	if s.Mean != 2.5 {
		t.Errorf("mean = %v, want 2.5", s.Mean)
	}
	// sd = sqrt(5/3), CI = 1.96·sd/2
	if want := 1.96 * 1.2909944487358056 / 2; s.CI95 < want-1e-12 || s.CI95 > want+1e-12 {
		t.Errorf("ci95 = %v, want %v", s.CI95, want)
	}
	if one := meanCI([]float64{7}); one.Mean != 7 || one.CI95 != 0 {
		t.Errorf("single value: %+v", one)
	}
}
