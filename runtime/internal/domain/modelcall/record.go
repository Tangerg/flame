package modelcall

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

type State string

const (
	Started   State = "started"
	Completed State = "completed"
	Failed    State = "failed"
	// Unknown means that nobody can tell whether the model did the work.
	Unknown State = "unknown"
)

func (State) Values() []State { return []State{Started, Completed, Failed, Unknown} }

func (s State) Settled() bool { return s != Started }

// Result is what is known about a call's end. Until then it has only its State.
type Result struct {
	State       State
	ServedModel string
	Usage       *chat.Usage
	Cost        Cost
}

func (r Result) Validate() error {
	if !slices.Contains(r.State.Values(), r.State) {
		return fmt.Errorf("modelcall: unknown state %q", r.State)
	}
	if r.Usage == nil {
		if _, priced := r.Cost.NanoUSD(); priced {
			return errors.New("modelcall: a price needs reported usage")
		}
		return nil
	}
	if r.State != Completed && r.State != Failed {
		return fmt.Errorf("modelcall: %s call reports usage", r.State)
	}
	return r.Usage.Validate()
}

// Record is a call as it stands now.
type Record struct {
	Call
	Result
	ProjectID   identity.ProjectID
	Failure     string
	FirstOutput *time.Duration
	FinishedAt  time.Time
}

func (r Record) Validate() error {
	if err := r.Call.Validate(); err != nil {
		return err
	}
	if err := r.Result.Validate(); err != nil {
		return err
	}
	if r.State.Settled() == r.FinishedAt.IsZero() || r.State.Settled() && r.FinishedAt.Before(r.StartedAt) {
		return fmt.Errorf("modelcall: %s call has an invalid end time", r.State)
	}
	if r.FirstOutput != nil && (!r.State.Settled() || *r.FirstOutput < 0) {
		return fmt.Errorf("modelcall: %s call has an invalid first output", r.State)
	}
	return instant.Validate(r.FinishedAt)
}

// Model is the one that answered, or the requested one when no answer names it.
func (r Record) Model() string {
	if r.ServedModel != "" {
		return r.ServedModel
	}
	return r.Selection.Model()
}

// Outcome is how a call ended for the one who made it.
type Outcome struct {
	// Response is nil when no usable answer arrived.
	Response *Response
	Cost     Cost
	Failure  string
	// FailureConfirmed is true when the model's own side refused or failed the
	// request. Every other failure without an answer leaves the call Unknown.
	FailureConfirmed bool
	FirstOutput      *time.Duration
	FinishedAt       time.Time
}

func (o Outcome) state() State {
	switch {
	case o.Response != nil && o.Failure == "":
		return Completed
	case o.Response != nil || o.FailureConfirmed:
		return Failed
	default:
		return Unknown
	}
}

// Settle returns the record of the ended call and the answer's document, which
// is empty when none arrived.
func (c Call) Settle(outcome Outcome) (Record, framevalue.JSON, error) {
	record := Record{
		Call: c, Result: Result{State: outcome.state(), Cost: outcome.Cost},
		Failure: outcome.Failure, FirstOutput: outcome.FirstOutput, FinishedAt: outcome.FinishedAt,
	}
	var document framevalue.JSON
	if response := outcome.Response; response != nil {
		record.ServedModel, record.Usage, document = response.servedModel, response.usage, response.document
	}
	if (record.State == Completed) != (record.Failure == "") {
		return Record{}, framevalue.JSON{}, errors.New("modelcall: a call that did not complete needs its failure")
	}
	return record, document, record.Validate()
}
