package sim

import "fmt"

// EventKind identifies what happened in an Event.
type EventKind int

const (
	RequestQueued EventKind = iota
	TripStarted
	Arrived
	DoorsOpened
	DoorsClosingStarted
	DoorsClosed
)

func (k EventKind) String() string {
	switch k {
	case RequestQueued:
		return "RequestQueued"
	case TripStarted:
		return "TripStarted"
	case Arrived:
		return "Arrived"
	case DoorsOpened:
		return "DoorsOpened"
	case DoorsClosingStarted:
		return "DoorsClosingStarted"
	case DoorsClosed:
		return "DoorsClosed"
	}
	return fmt.Sprintf("EventKind(%d)", int(k))
}

// NoCar is the Event.Car value for events not tied to a car.
const NoCar = -1

// Event is one entry in the simulation's event log. The log is the record of
// a run: the UI, metrics and replay all read from it.
type Event struct {
	Tick  int
	Car   int // car index, or NoCar
	Kind  EventKind
	Floor int
}

func (e Event) String() string {
	car := "-"
	if e.Car != NoCar {
		car = fmt.Sprintf("car%d", e.Car)
	}
	t := fmt.Sprintf("t=%d.%ds", e.Tick/10, e.Tick%10)
	return fmt.Sprintf("%-9s %-5s %-19s floor=%d", t, car, e.Kind, e.Floor)
}
