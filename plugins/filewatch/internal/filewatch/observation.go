package filewatch

import (
	"cmp"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type Kind string

const (
	Changed Kind = "changed"
	Resync  Kind = "resync"
)

// Capture is what the watch saw, with the rule and the caller that the Run
// starts with. Later edits of the rule do not change it.
type Capture struct {
	Revision   int64                `json:"revision"`
	Kind       Kind                 `json:"kind"`
	Paths      []string             `json:"paths"`
	ObservedAt time.Time            `json:"observedAt"`
	Trigger    Draft                `json:"trigger"`
	Invocation framecall.Invocation `json:"invocation"`
}

type Destination struct {
	SessionID identity.SessionID `json:"sessionId"`
	RunID     identity.RunID     `json:"runId"`
}

// Refusal is why no Run started. Runtime reported it, or the target Session is
// not where the rule expects it.
type Refusal struct {
	Code string `json:"code"`
	// What the code alone does not say.
	Message string `json:"message,omitempty"`
}

func (r *Refusal) Error() string { return cmp.Or(r.Message, r.Code) }

// Event is a capture and what became of it. While its Run still has to start,
// it has neither a destination nor a refusal.
type Event struct {
	Capture     Capture      `json:"capture"`
	Destination *Destination `json:"destination,omitzero"`
	Refusal     *Refusal     `json:"refusal,omitzero"`
}

// Observation ends once, with the Run that Runtime started for it or with the
// reason why it never will.
type Observation struct{ event Event }

func NewObservation(event Event) (Observation, error) {
	trigger, err := newTrigger(event.Capture.Trigger)
	if err != nil {
		return Observation{}, err
	}
	if err := event.Capture.validate(); err != nil {
		return Observation{}, err
	}
	if event.Destination != nil && (event.Refusal != nil || !event.Capture.startsIn(*event.Destination)) {
		return Observation{}, ErrInvalid
	}
	if event.Refusal != nil && event.Refusal.Code == "" {
		return Observation{}, ErrInvalid
	}
	event.Capture.Trigger = trigger.Draft()
	event.Capture.Paths = slices.Clone(event.Capture.Paths)
	event.Capture.ObservedAt = event.Capture.ObservedAt.UTC()
	return Observation{event}, nil
}

func (c Capture) validate() error {
	if c.Revision < 1 || c.Revision > exactint.Maximum || c.ObservedAt.IsZero() || !slices.Contains(c.Kind.JSONSchemaEnum(), string(c.Kind)) || !c.observesTriggerPaths() {
		return ErrInvalid
	}
	if err := extension.ValidateInvocation(c.Invocation); err != nil {
		return ErrInvalid.Wrap(err)
	}
	if c.Invocation.Origin != extension.Automatic || c.Invocation.Parent != "" || c.Invocation.Target.Scope != extension.ScopeInstallation {
		return ErrInvalid
	}
	return nil
}

func (c Capture) observesTriggerPaths() bool {
	seen := make(map[string]bool, len(c.Paths))
	for _, path := range c.Paths {
		if !slices.Contains(c.Trigger.Paths, path) || seen[path] {
			return false
		}
		seen[path] = true
	}
	return len(seen) != 0 && (c.Kind != Resync || slices.Equal(c.Paths, c.Trigger.Paths))
}

func (c Capture) startsIn(destination Destination) bool {
	target := c.Trigger.TargetSessionID
	return !destination.SessionID.IsZero() && !destination.RunID.IsZero() && (target == "" || target == destination.SessionID.String())
}

func (o Observation) Event() Event {
	event := o.event
	event.Capture.Paths = slices.Clone(event.Capture.Paths)
	event.Capture.Trigger.Paths = slices.Clone(event.Capture.Trigger.Paths)
	return event
}

func (o Observation) ID() string { return o.event.Capture.Invocation.ID }

func (o Observation) Start(destination Destination) (Observation, error) {
	return o.end(Event{Capture: o.event.Capture, Destination: &destination})
}

func (o Observation) Refuse(refusal *Refusal) (Observation, error) {
	return o.end(Event{Capture: o.event.Capture, Refusal: refusal})
}

func (o Observation) end(event Event) (Observation, error) {
	if o.event.Destination != nil || o.event.Refusal != nil {
		return Observation{}, errors.New("filewatch: the observation has already ended")
	}
	return NewObservation(event)
}

func (o Observation) Input() (string, error) {
	capture := o.event.Capture
	payload := struct {
		Revision   int64     `json:"revision"`
		Kind       Kind      `json:"kind"`
		Paths      []string  `json:"paths"`
		ObservedAt time.Time `json:"observedAt"`
	}{capture.Revision, capture.Kind, capture.Paths, capture.ObservedAt}
	context, err := json.Marshal(payload, jsontext.EscapeForHTML(true))
	if err != nil {
		return "", err
	}
	return capture.Trigger.Instructions + "\n\n<flame-file-observation>\n" + string(context) + "\n</flame-file-observation>", nil
}

type Header struct {
	ID          string       `json:"id"`
	Revision    int64        `json:"revision"`
	Kind        Kind         `json:"kind"`
	ObservedAt  time.Time    `json:"observedAt"`
	FirstPath   string       `json:"firstPath"`
	PathCount   int          `json:"pathCount"`
	Destination *Destination `json:"destination,omitzero"`
	Refusal     *Refusal     `json:"refusal,omitzero"`
}

func (o Observation) Header() Header {
	capture := o.event.Capture
	return Header{
		ID: o.ID(), Revision: capture.Revision, Kind: capture.Kind, ObservedAt: capture.ObservedAt,
		FirstPath: capture.Paths[0], PathCount: len(capture.Paths),
		Destination: o.event.Destination, Refusal: o.event.Refusal,
	}
}

type Phase string

const (
	Inactive Phase = "inactive"
	Disabled Phase = "disabled"
	Watching Phase = "watching"
	Failed   Phase = "failed"
)

type Status struct {
	Revision int64  `json:"revision"`
	Phase    Phase  `json:"phase"`
	Error    string `json:"error,omitempty"`
	// DispatchError is why an observation still waits, unless its Session is busy.
	DispatchError string `json:"dispatchError,omitempty"`
}

func (Kind) JSONSchemaEnum() []string {
	return []string{string(Changed), string(Resync)}
}

func (Phase) JSONSchemaEnum() []string {
	return []string{string(Inactive), string(Disabled), string(Watching), string(Failed)}
}
