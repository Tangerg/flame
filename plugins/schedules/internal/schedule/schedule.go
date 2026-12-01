package schedule

import (
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/exactint"
	flamemodel "github.com/Tangerg/flame/packages/go-sdk/model"
)

var ErrNotFound = errors.New("schedule: not found")

var ErrRevisionConflict = errors.New("schedule: revision conflict")

var errRevisionExhausted = errors.New("schedule: revision exhausted")

var (
	errIDRequired           = errors.New("schedule: id is required")
	ErrRevisionRequired     = errors.New("schedule: expected revision is required")
	ErrInstructionsRequired = errors.New("schedule: instructions is required")
	ErrInvalidProject       = errors.New("schedule: invalid project")
	ErrInvalidCron          = errors.New("schedule: invalid cron")
)

type Draft struct {
	ProjectID      string               `json:"projectId,omitempty"`
	Title          string               `json:"title"`
	Instructions   string               `json:"instructions"`
	CWD            string               `json:"cwd"`
	ModelSelection flamemodel.Selection `json:"modelSelection"`
	Cron           string               `json:"cron"`
	TimeZone       string               `json:"timeZone"`
	Enabled        bool                 `json:"enabled"`
}

func (d Draft) Validate() error {
	if err := validateInstructions(d.Instructions); err != nil {
		return err
	}
	_, err := newRecurrence(d.Cron, d.TimeZone)
	return err
}

type Snapshot struct {
	ProjectID      string               `json:"projectId,omitempty"`
	ID             string               `json:"id"`
	Title          string               `json:"title"`
	Instructions   string               `json:"instructions"`
	CWD            string               `json:"cwd"`
	ModelSelection flamemodel.Selection `json:"modelSelection"`
	Cron           string               `json:"cron"`
	TimeZone       string               `json:"timeZone"`
	LastRunAt      time.Time            `json:"lastRunAt,omitzero"`
	NextRunAt      time.Time            `json:"nextRunAt,omitzero"`
	CreatedAt      time.Time            `json:"createdAt"`
	Revision       uint64               `json:"revision"`
}

type Schedule struct {
	projectID      string
	id             scheduleIdentity
	title          string
	instructions   string
	cwd            string
	modelSelection flamemodel.Selection
	recurrence     Recurrence
	lastRunAt      time.Time
	nextRunAt      time.Time
	createdAt      time.Time
	revision       exactint.Counter
}

func New(id string, draft Draft, createdAt time.Time) (Schedule, error) {
	parsedID, err := parseScheduleID(id)
	if err != nil {
		return Schedule{}, err
	}
	if err := validateInstructions(draft.Instructions); err != nil {
		return Schedule{}, err
	}
	recurrence, err := newRecurrence(draft.Cron, draft.TimeZone)
	if err != nil {
		return Schedule{}, err
	}
	createdAt = canonicalTime(createdAt)
	value := Schedule{
		id: parsedID, projectID: draft.ProjectID, title: draft.Title, instructions: draft.Instructions, cwd: draft.CWD,
		modelSelection: draft.ModelSelection, recurrence: recurrence,
		createdAt: createdAt, revision: exactint.First(),
	}
	if err := value.Validate(); err != nil {
		return Schedule{}, err
	}
	if err := value.reschedule(draft.Enabled, createdAt); err != nil {
		return Schedule{}, err
	}
	return value, nil
}

func Restore(snapshot Snapshot) (Schedule, error) {
	parsedID, err := parseScheduleID(snapshot.ID)
	if err != nil {
		return Schedule{}, err
	}
	revision, err := exactint.Restore(snapshot.Revision)
	if err != nil {
		return Schedule{}, errRevisionExhausted
	}
	recurrence, err := newRecurrence(snapshot.Cron, snapshot.TimeZone)
	if err != nil {
		return Schedule{}, err
	}
	value := Schedule{
		id: parsedID, projectID: snapshot.ProjectID, title: snapshot.Title, instructions: snapshot.Instructions,
		cwd: snapshot.CWD, modelSelection: snapshot.ModelSelection, recurrence: recurrence,
		lastRunAt: canonicalTime(snapshot.LastRunAt),
		nextRunAt: canonicalTime(snapshot.NextRunAt), createdAt: canonicalTime(snapshot.CreatedAt),
		revision: revision,
	}
	if err := value.Validate(); err != nil {
		return Schedule{}, err
	}
	return value, nil
}

func (s Schedule) advanceRevision() (Schedule, error) {
	if s.revision.IsZero() {
		return Schedule{}, ErrRevisionRequired
	}
	next, err := s.revision.Next()
	if err != nil {
		return Schedule{}, errRevisionExhausted
	}
	s.revision = next
	return s, nil
}

func (s Schedule) Validate() error {
	if err := s.id.validate(); err != nil {
		return err
	}
	if err := s.execution().validate(); err != nil {
		return err
	}
	if s.recurrence.zone == nil {
		return ErrInvalidCron
	}
	if s.revision.IsZero() {
		return ErrRevisionRequired
	}
	if s.createdAt.IsZero() {
		return errors.New("schedule: creation time is required")
	}
	if !s.lastRunAt.IsZero() && s.lastRunAt.Before(s.createdAt) {
		return errors.New("schedule: last run precedes creation")
	}
	return nil
}

func validateInstructions(instructions string) error {
	if strings.TrimSpace(instructions) == "" {
		return ErrInstructionsRequired
	}
	return nil
}

func (s *Schedule) reschedule(enabled bool, after time.Time) error {
	if !enabled {
		s.nextRunAt = time.Time{}
		return nil
	}
	next, err := s.recurrence.next(after)
	if err != nil {
		return err
	}
	s.nextRunAt = next
	return nil
}

func (s Schedule) Snapshot() Snapshot {
	return Snapshot{
		ID: s.id.String(), ProjectID: s.projectID, Title: s.title, Instructions: s.instructions, CWD: s.cwd,
		ModelSelection: s.modelSelection, Cron: s.recurrence.Cron(), TimeZone: s.recurrence.TimeZone(),
		LastRunAt: s.lastRunAt, NextRunAt: s.nextRunAt, CreatedAt: s.createdAt,
		Revision: s.revision.Value(),
	}
}

func (s Schedule) ID() string                           { return s.id.String() }
func (s Schedule) Title() string                        { return s.title }
func (s Schedule) Instructions() string                 { return s.instructions }
func (s Schedule) ProjectID() string                    { return s.projectID }
func (s Schedule) CWD() string                          { return s.cwd }
func (s Schedule) ModelSelection() flamemodel.Selection { return s.modelSelection }
func (s Schedule) Recurrence() Recurrence               { return s.recurrence }
func (s Schedule) Enabled() bool                        { return !s.nextRunAt.IsZero() }
func (s Schedule) LastRunAt() time.Time                 { return s.lastRunAt }
func (s Schedule) NextRunAt() time.Time                 { return s.nextRunAt }
func (s Schedule) CreatedAt() time.Time                 { return s.createdAt }
func (s Schedule) Revision() uint64                     { return s.revision.Value() }
