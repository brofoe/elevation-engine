package sim

import "fmt"

// EventKind identifies what happened in an Event.
type EventKind int

const (
	PassengerArrived EventKind = iota // a passenger appears at a landing
	Boarded                           // a passenger starts boarding a car
	Alighted                          // a passenger has left the car
	Departed                          // a car starts a trip (start delay included)
	Arrived                           // a car stops at a floor
	DoorsOpened
	DoorsClosingStarted
	DoorsClosed
	RecallStarted // Phase I fire recall begins; Floor is the recall level
	Recalled      // a car is at the recall level with doors open and empty
	OutOfService  // a car stops taking calls; it still delivers its riders
	InService     // an out-of-service car takes calls again
	Stuck         // a car stops dead in the hoistway (fault); riders are trapped
	Released      // a stuck car is freed and levels to the nearest floor
	PowerLost     // normal power fails: every car stops where it is
	StandbyOn     // standby power supplies the elevators; Floor is where cars are lowered
	PhaseII       // firefighters take a recalled car (Phase II); Target is their floor
	RecallEnded   // the fire alarm is reset: cars return to normal service
	PowerRestored // normal power returns: cars return to normal service
)

func (k EventKind) String() string {
	switch k {
	case PassengerArrived:
		return "PassengerArrived"
	case Boarded:
		return "Boarded"
	case Alighted:
		return "Alighted"
	case Departed:
		return "Departed"
	case Arrived:
		return "Arrived"
	case DoorsOpened:
		return "DoorsOpened"
	case DoorsClosingStarted:
		return "DoorsClosingStarted"
	case DoorsClosed:
		return "DoorsClosed"
	case RecallStarted:
		return "RecallStarted"
	case Recalled:
		return "Recalled"
	case OutOfService:
		return "OutOfService"
	case InService:
		return "InService"
	case Stuck:
		return "Stuck"
	case Released:
		return "Released"
	case PowerLost:
		return "PowerLost"
	case StandbyOn:
		return "StandbyOn"
	case PhaseII:
		return "PhaseII"
	case RecallEnded:
		return "RecallEnded"
	case PowerRestored:
		return "PowerRestored"
	}
	return fmt.Sprintf("EventKind(%d)", int(k))
}

// NoCar is the Event.Car value for events not tied to a car.
const NoCar = -1

// Event is one entry in the simulation's event log. The log is the record of
// a run: the UI, metrics and replay all read from it.
type Event struct {
	Tick      int       `json:"tick"`
	Kind      EventKind `json:"kind"`
	Car       int       `json:"car"`       // car index, or NoCar
	Floor     int       `json:"floor"`     // where it happened; for Departed, the floor left
	Target    int       `json:"target"`    // Departed: the floor the car is heading to
	Passenger int       `json:"passenger"` // passenger ID (from 1), or 0 if none
	Load      int       `json:"load"`      // persons in the car after the event
}

func (e Event) String() string {
	t := fmt.Sprintf("t=%d.%ds", e.Tick/10, e.Tick%10)
	car := "-"
	if e.Car != NoCar {
		car = fmt.Sprintf("car%d", e.Car)
	}
	detail := fmt.Sprintf("floor=%d", e.Floor)
	switch e.Kind {
	case Departed:
		detail = fmt.Sprintf("floor=%d -> %d load=%d", e.Floor, e.Target, e.Load)
	case PassengerArrived:
		detail = fmt.Sprintf("floor=%d p%d -> %d", e.Floor, e.Passenger, e.Target)
	case Boarded, Alighted:
		detail = fmt.Sprintf("floor=%d p%d load=%d", e.Floor, e.Passenger, e.Load)
	case PhaseII:
		detail = fmt.Sprintf("floor=%d -> %d", e.Floor, e.Target)
	}
	return fmt.Sprintf("%-9s %-5s %-19s %s", t, car, e.Kind, detail)
}
