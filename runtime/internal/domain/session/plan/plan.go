package plan

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/instant"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
)

type Status string

const (
	StatusPending    Status = Status(planworkflow.PlanStatusPending)
	StatusInProgress Status = Status(planworkflow.PlanStatusInProgress)
	StatusCompleted  Status = Status(planworkflow.PlanStatusCompleted)
)

var statuses = [...]Status{StatusPending, StatusInProgress, StatusCompleted}

func (s Status) Valid() bool {
	return slices.Contains(statuses[:], s)
}

func (Status) JSONSchemaEnum() []string {
	values := make([]string, len(statuses))
	for index, status := range statuses {
		values[index] = string(status)
	}
	return values
}

type Step struct {
	ID          string
	Description string
	Status      Status
}

var (
	ErrInvalid          = errors.New("plan: invalid plan")
	ErrRevisionConflict = errors.New("plan: revision conflict")
)

func ProposalOf(steps []Step) planworkflow.Proposal {
	proposal := planworkflow.Proposal{Steps: make([]planworkflow.Step, len(steps))}
	for index, step := range steps {
		proposal.Steps[index] = planworkflow.Step{ID: step.ID, Description: step.Description, Status: planworkflow.PlanStatus(step.Status)}
	}
	return proposal
}

func StepsOf(proposal planworkflow.Proposal) []Step {
	steps := make([]Step, len(proposal.Steps))
	for i, step := range proposal.Steps {
		steps[i] = Step{ID: step.ID, Description: step.Description, Status: Status(step.Status)}
	}
	return steps
}

func ValidateSteps(steps []Step) error {
	seen := make(map[string]struct{}, len(steps))
	for index, step := range ProposalOf(steps).Steps {
		if _, ok := seen[step.ID]; ok {
			return fmt.Errorf("%w: duplicate step identity at %d", ErrInvalid, index)
		}
		seen[step.ID] = struct{}{}
		if err := step.Validate(); err != nil {
			return fmt.Errorf("%w: step %d: %w", ErrInvalid, index, err)
		}
	}
	return nil
}

// Document is what one author decided. A Session whose history holds no Plan
// has the zero Document.
type Document struct {
	Author plugin.BindingChoice
	Steps  []Step
}

func (d Document) Authored() bool { return d.Author != (plugin.BindingChoice{}) }

func (d Document) Validate() error {
	if !d.Authored() {
		if len(d.Steps) > 0 {
			return fmt.Errorf("%w: steps have no author", ErrInvalid)
		}
		return nil
	}
	if err := d.Author.Validate(); err != nil {
		return fmt.Errorf("%w: author: %w", ErrInvalid, err)
	}
	return ValidateSteps(d.Steps)
}

func (d Document) Equal(other Document) bool {
	return d.Author == other.Author && slices.Equal(d.Steps, other.Steps)
}

func (d Document) Clone() Document {
	d.Steps = append([]Step{}, d.Steps...)
	return d
}

type Snapshot struct {
	Document
	Revision  uint64
	UpdatedAt time.Time
}

type State struct {
	document  Document
	revision  exactint.Counter
	updatedAt time.Time
}

type Current struct{ state *State }

type Version struct {
	revision  exactint.Counter
	committed bool
}

func Restore(snapshot Snapshot) (State, error) {
	revision, err := exactint.Restore(snapshot.Revision)
	if err != nil {
		return State{}, fmt.Errorf("%w: revision: %w", ErrInvalid, err)
	}
	state := State{document: snapshot.Document.Clone(), revision: revision, updatedAt: snapshot.UpdatedAt.UTC()}
	if err := state.Validate(); err != nil {
		return State{}, err
	}
	return state, nil
}

func CurrentOf(state State) (Current, error) {
	if err := state.Validate(); err != nil {
		return Current{}, err
	}
	return Current{state: &state}, nil
}

// Authored returns the current version while it holds a Plan.
func (c Current) Authored() (State, bool) {
	if c.state == nil || !c.state.document.Authored() {
		return State{}, false
	}
	return *c.state, true
}

func (c Current) Document() Document {
	if c.state == nil {
		return Document{}
	}
	return c.state.Document()
}

func (c Current) Version() Version {
	if c.state == nil {
		return Version{}
	}
	return Version{revision: c.state.revision, committed: true}
}

func (c Current) Replace(document Document, at time.Time) (State, error) {
	revision := exactint.First()
	if c.state != nil {
		if at.Before(c.state.updatedAt) {
			return State{}, fmt.Errorf("%w: replacement time precedes current state", ErrInvalid)
		}
		next, err := c.state.revision.Next()
		if err != nil {
			return State{}, fmt.Errorf("%w: revision: %w", ErrInvalid, err)
		}
		revision = next
	}
	return Restore(Snapshot{Document: document, Revision: revision.Value(), UpdatedAt: at})
}

func (s State) Validate() error {
	if err := s.document.Validate(); err != nil {
		return err
	}
	if s.revision.IsZero() {
		return fmt.Errorf("%w: committed Plan revision must be positive", ErrInvalid)
	}
	if s.updatedAt.IsZero() {
		return fmt.Errorf("%w: committed Plan has no update time", ErrInvalid)
	}
	if err := instant.Validate(s.updatedAt); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

func (s State) Document() Document { return s.document.Clone() }

func (s State) Revision() uint64 { return s.revision.Value() }

func (s State) UpdatedAt() time.Time { return s.updatedAt }

func (s State) Snapshot() Snapshot {
	return Snapshot{Document: s.Document(), Revision: s.revision.Value(), UpdatedAt: s.updatedAt}
}

func (v Version) IsUnwritten() bool { return !v.committed }

func (v Version) Revision() (uint64, bool) { return v.revision.Value(), v.committed }

func (v Version) AdvancesTo(next State) error {
	expected := exactint.First()
	if v.committed {
		var err error
		expected, err = v.revision.Next()
		if err != nil {
			return fmt.Errorf("%w: revision: %w", ErrInvalid, err)
		}
	}
	if next.revision != expected {
		return fmt.Errorf("%w: replacement revision %d does not follow version %s", ErrInvalid, next.revision.Value(), v)
	}
	return nil
}

func (v Version) String() string {
	if !v.committed {
		return "unwritten"
	}
	return fmt.Sprintf("revision %d", v.revision.Value())
}
