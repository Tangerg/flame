package run

import "github.com/Tangerg/flame/sdk/go/identity"

type State string

const (
	Running  State = "running"
	Waiting  State = "waiting"
	Finished State = "finished"
)

func (s State) Valid() bool { return s.IsOpen() || s.IsTerminal() }

func (s State) IsTerminal() bool { return s == Finished }

func (s State) IsOpen() bool { return s == Running || s == Waiting }

type Lifecycle interface {
	state() State
}

type ActiveSegment struct {
	ID identity.SegmentID
}

type Parked struct{}

type Termination struct {
	Ending      Ending
	MessageMark MessageMark
}

func (ActiveSegment) state() State { return Running }
func (Parked) state() State        { return Waiting }
func (Termination) state() State   { return Finished }
