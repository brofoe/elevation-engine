package sim

import (
	"math"
	"testing"
)

// TestProfileRespectsLimits checks trips of many lengths, from one that never
// reaches full acceleration to one with a long cruise: the profile must end
// exactly at the distance, never move backwards, and stay within the speed
// and acceleration limits.
func TestProfileRespectsLimits(t *testing.T) {
	limits := DefaultConfig().Motion
	const eps = 1e-9
	for _, d := range []float64{0.01, 0.3, 1, 3.5, 7, 31.5, 66.5, 200} {
		p := PlanTrip(d, limits)
		if p.Duration <= 0 {
			t.Fatalf("d=%v: duration %v", d, p.Duration)
		}
		if pos, vel, acc := p.At(p.Duration); pos != d || vel != 0 || acc != 0 {
			t.Errorf("d=%v: end state (%v, %v, %v), want (%v, 0, 0)", d, pos, vel, acc, d)
		}
		// Integrating the segments should also arrive at d; this catches
		// planning errors that the snap at Duration would otherwise hide.
		if pos, vel, _ := p.At(p.Duration - 1e-12); math.Abs(pos-d) > 1e-6 || math.Abs(vel) > 1e-6 {
			t.Errorf("d=%v: just before end pos=%v vel=%v", d, pos, vel)
		}
		prev := 0.0
		for i := 0; i <= 10000; i++ {
			tt := p.Duration * float64(i) / 10000
			pos, vel, acc := p.At(tt)
			if pos < prev-eps {
				t.Fatalf("d=%v t=%v: moved backwards %v -> %v", d, tt, prev, pos)
			}
			if vel > limits.MaxSpeed+eps || vel < -eps {
				t.Fatalf("d=%v t=%v: speed %v out of range", d, tt, vel)
			}
			if math.Abs(acc) > limits.MaxAccel+eps {
				t.Fatalf("d=%v t=%v: accel %v exceeds limit", d, tt, acc)
			}
			prev = pos
		}
	}
}

func TestProfileReachesMaxSpeedOnLongTrips(t *testing.T) {
	limits := DefaultConfig().Motion
	if p := PlanTrip(66.5, limits); p.PeakSpeed != limits.MaxSpeed {
		t.Errorf("peak speed %v, want %v", p.PeakSpeed, limits.MaxSpeed)
	}
	if p := PlanTrip(1, limits); p.PeakSpeed >= limits.MaxSpeed {
		t.Errorf("1 m trip peak speed %v should be below max", p.PeakSpeed)
	}
}

func TestZeroLengthTrip(t *testing.T) {
	p := PlanTrip(0, DefaultConfig().Motion)
	if p.Duration != 0 {
		t.Errorf("duration %v, want 0", p.Duration)
	}
}
