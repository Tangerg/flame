package run

import (
	"errors"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
)

type Ending interface {
	Outcome() runoutcome.Kind
	validate() error
}

type Completed struct{}

type Canceled struct{ Detail string }

type Failed struct{ Failure Failure }

type TimedOut struct{ Detail string }

type Lost struct{ Loss Loss }

func (Completed) Outcome() runoutcome.Kind { return runoutcome.Completed }
func (Canceled) Outcome() runoutcome.Kind  { return runoutcome.Canceled }
func (Failed) Outcome() runoutcome.Kind    { return runoutcome.Failed }
func (TimedOut) Outcome() runoutcome.Kind  { return runoutcome.TimedOut }
func (Lost) Outcome() runoutcome.Kind      { return runoutcome.Lost }

func (Completed) validate() error { return nil }

func (c Canceled) validate() error { return validateEndingDetail(c.Detail) }

func (f Failed) validate() error { return f.Failure.Validate() }

func (t TimedOut) validate() error { return validateEndingDetail(t.Detail) }

func (l Lost) validate() error { return l.Loss.Validate() }

func validateEndingDetail(detail string) error {
	if detail != strings.TrimSpace(detail) {
		return errors.New("run: ending detail has surrounding whitespace")
	}
	return nil
}

func ValidateEnding(ending Ending) error {
	switch ending.(type) {
	case nil:
		return errors.New("run: terminal Run has no ending")
	case Completed, Canceled, Failed, TimedOut, Lost:
		return ending.validate()
	default:
		// Pointer variants would let callers change committed facts and bypass
		// the value variants consumed by the aggregate's queries.
		return errors.New("run: ending must be an immutable value variant")
	}
}
