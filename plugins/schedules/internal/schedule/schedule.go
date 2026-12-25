package schedule

import (
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/exactint"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

var ErrNotFound = errors.New("schedule: not found")

var ErrRevisionConflict = errors.New("schedule: revision conflict")

var errRevisionExhausted = errors.New("schedule: revision exhausted")

var (
	errIDRequired           = errors.New("schedule: id is required")
	ErrRevisionRequired     = errors.New("schedule: expected revision is required")
	ErrInstructionsRequired = errors.New("schedule: instructions is required")
	ErrInvalidProject       = errkind.New("schedule: invalid project")
	ErrInvalidCron          = errkind.New("schedule: invalid cron")
)

type Draft struct {
	ProjectID      string               `json:"projectId,omitempty"`
	Title          string               `json:"title"`
	Instructions   string               `json:"instructions"`
	CWD            string               `json:"cwd"`
	ModelSelection flamemodel.Selection `json:"modelSelection,omitzero"`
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

// Workspace is a folder as Runtime resolved it. The zero value is the default
// workspace of Runtime.
type Workspace struct {
	ID   string
	Path string
}

type Snapshot struct {
	WorkspaceID    string               `json:"workspaceId,omitempty"`
	ProjectID      string               `json:"projectId,omitempty"`
	ID             string               `json:"id"`
	Title          string               `json:"title"`
	Instructions   string               `json:"instructions"`
	CWD            string               `json:"cwd"`
	ModelSelection flamemodel.Selection `json:"modelSelection"`
	Cron           string               `json:"cron"`
	TimeZone       string               `json:"timeZone"`
	NextRunAt      time.Time            `json:"nextRunAt,omitzero"`
	CreatedAt      time.Time            `json:"createdAt"`
	Revision       uint64               `json:"revision"`
}

// Schedule is a definition and the time it is due next. Its revision counts the
// edits of the definition.
type Schedule struct {
	projectID      string
	id             scheduleIdentity
	title          string
	instructions   string
	workspace      Workspace
	modelSelection flamemodel.Selection
	recurrence     Recurrence
	nextRunAt      time.Time
	createdAt      time.Time
	revision       exactint.Counter
}

func New(id string, draft Draft, workspace Workspace, createdAt time.Time) (Schedule, error) {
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
		id: parsedID, projectID: draft.ProjectID, title: draft.Title, instructions: draft.Instructions, workspace: workspace,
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
		workspace: Workspace{ID: snapshot.WorkspaceID, Path: snapshot.CWD}, modelSelection: snapshot.ModelSelection, recurrence: recurrence,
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
	if (s.workspace.ID == "") != (s.workspace.Path == "") {
		return errors.New("schedule: a workspace needs both its identity and its path")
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
		ID: s.id.String(), ProjectID: s.projectID, Title: s.title, Instructions: s.instructions, CWD: s.workspace.Path, WorkspaceID: s.workspace.ID,
		ModelSelection: s.modelSelection, Cron: s.recurrence.Cron(), TimeZone: s.recurrence.TimeZone(),
		NextRunAt: s.nextRunAt, CreatedAt: s.createdAt,
		Revision: s.revision.Value(),
	}
}

func (s Schedule) execution() Execution {
	return Execution{
		ProjectID: s.projectID, Title: s.title, Instructions: s.instructions, WorkspaceID: s.workspace.ID,
		ModelSelection: s.modelSelection,
	}
}

func (s Schedule) ID() string       { return s.id.String() }
func (s Schedule) Enabled() bool    { return !s.nextRunAt.IsZero() }
func (s Schedule) Revision() uint64 { return s.revision.Value() }
