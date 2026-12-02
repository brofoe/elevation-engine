package sim

import "math"

// MotionLimits bounds a car's motion. Real lifts limit jerk (rate of change of
// acceleration) as well as acceleration, because jerk is what passengers feel
// as a lurch; typical values are 1.0–2.0 m/s³.
type MotionLimits struct {
	MaxSpeed float64 // m/s
	MaxAccel float64 // m/s²
	MaxJerk  float64 // m/s³
}

// Profile is a planned rest-to-rest trip with an S-curve velocity profile:
// jerk-limited ramps into and out of a constant-acceleration phase, an
// optional cruise at peak speed, then the mirror image to stop. It covers up
// to seven segments; short trips skip the cruise and may never reach
// MaxAccel or MaxSpeed.
//
// The profile is evaluated in closed form from elapsed time, never by
// summing per-tick steps, so rounding error cannot accumulate and the trip
// ends exactly at Distance.
type Profile struct {
	Distance  float64 // meters, >= 0
	Duration  float64 // seconds
	PeakSpeed float64 // m/s

	segs     []segment
	accelDur float64 // seconds spent speeding up (and, by symmetry, braking)
}

type segment struct {
	start, dur float64 // seconds
	jerk       float64 // m/s³, constant over the segment
	p, v, a    float64 // state at segment start
}

// PlanTrip plans a rest-to-rest trip of distance meters within limits.
func PlanTrip(distance float64, l MotionLimits) Profile {
	if distance <= 0 {
		return Profile{}
	}
	A, J := l.MaxAccel, l.MaxJerk

	vp := l.MaxSpeed
	if vp*accelTime(vp, A, J) > distance {
		vp = peakSpeed(distance, A, J) // too short to reach MaxSpeed
	}

	ap := A // peak acceleration actually reached
	if vp < A*A/J {
		ap = math.Sqrt(vp * J)
	}
	tj := ap / J                            // each jerk ramp
	tc := math.Max(vp/ap-tj, 0)             // constant acceleration
	tv := math.Max(distance/vp-vp/ap-tj, 0) // cruise

	p := Profile{Distance: distance, PeakSpeed: vp}
	var t, pos, vel, acc float64
	for _, s := range [...]struct{ dur, jerk float64 }{
		{tj, J}, {tc, 0}, {tj, -J}, // accelerate
		{tv, 0},                    // cruise
		{tj, -J}, {tc, 0}, {tj, J}, // brake
	} {
		if s.dur <= 0 {
			continue
		}
		p.segs = append(p.segs, segment{start: t, dur: s.dur, jerk: s.jerk, p: pos, v: vel, a: acc})
		pos, vel, acc = integrate(pos, vel, acc, s.jerk, s.dur)
		t += s.dur
	}
	p.Duration = t
	p.accelDur = 2*tj + tc
	return p
}

// Phases returns the distances covered speeding up, cruising at peak speed
// and braking. The profile is symmetric, so the first and last are equal.
func (p Profile) Phases() (accel, cruise, brake float64) {
	if p.Distance == 0 {
		return 0, 0, 0
	}
	accel, _, _ = p.At(p.accelDur)
	accel = math.Min(accel, p.Distance/2)
	return accel, p.Distance - 2*accel, accel
}

// At returns distance traveled, speed and acceleration t seconds into the
// trip. Acceleration is positive while speeding up and negative while
// braking. At or after Duration it returns exactly (Distance, 0, 0).
func (p Profile) At(t float64) (pos, vel, acc float64) {
	if t >= p.Duration {
		return p.Distance, 0, 0
	}
	if t <= 0 {
		return 0, 0, 0
	}
	i := len(p.segs) - 1
	for i > 0 && p.segs[i].start > t {
		i--
	}
	s := p.segs[i]
	return integrate(s.p, s.v, s.a, s.jerk, t-s.start)
}

// integrate advances a constant-jerk state by dt seconds.
func integrate(p, v, a, j, dt float64) (float64, float64, float64) {
	return p + v*dt + a*dt*dt/2 + j*dt*dt*dt/6,
		v + a*dt + j*dt*dt/2,
		a + j*dt
}

// accelTime is how long it takes to go from rest to speed v.
func accelTime(v, A, J float64) float64 {
	if v >= A*A/J {
		return v/A + A/J
	}
	return 2 * math.Sqrt(v/J)
}

// peakSpeed solves v·accelTime(v) = d: the highest speed from which a trip of
// d meters can still accelerate and brake symmetrically.
func peakSpeed(d, A, J float64) float64 {
	// Case 1: MaxAccel is reached. v² + v·A²/J − d·A = 0.
	b := A * A / J
	if v := (-b + math.Sqrt(b*b+4*d*A)) / 2; v >= b {
		return v
	}
	// Case 2: acceleration peaks below MaxAccel. 2·v^(3/2)/√J = d.
	return math.Cbrt(d * d * J / 4)
}
