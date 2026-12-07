package schedule

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/exactint"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type Patch struct {
	ProjectID      *string          `json:"projectId,omitzero"`
	Title          *string          `json:"title,omitzero"`
	Instructions   *string          `json:"instructions,omitzero"`
	CWD            *string          `json:"cwd,omitzero"`
	ModelSelection flamemodel.Patch `json:"modelSelection,omitzero"`
	Cron           *string          `json:"cron,omitzero"`
	TimeZone       *string          `json:"timeZone,omitzero"`
	Enabled        *bool            `json:"enabled,omitzero"`
}

type Replacement struct {
	expectedRevision exactint.Counter
	state            Schedule
}

func (r Replacement) ExpectedRevision() uint64 { return r.expectedRevision.Value() }
func (r Replacement) State() Schedule          { return r.state }

func (s Schedule) Edit(p Patch, after time.Time) (Replacement, error) {
	next, err := s.advanceRevision()
	if err != nil {
		return Replacement{}, err
	}
	if p.Title != nil {
		next.title = *p.Title
	}
	if p.Instructions != nil {
		next.instructions = *p.Instructions
	}
	if p.ProjectID != nil {
		next.projectID = *p.ProjectID
	}
	if p.CWD != nil {
		next.cwd = *p.CWD
	}
	next.modelSelection, err = p.ModelSelection.Apply(s.modelSelection)
	if err != nil {
		return Replacement{}, err
	}
	recurrence, changed, err := s.recurrence.patched(p.Cron, p.TimeZone)
	if err != nil {
		return Replacement{}, err
	}
	next.recurrence = recurrence
	if err := next.Validate(); err != nil {
		return Replacement{}, err
	}
	enabled := s.Enabled()
	if p.Enabled != nil {
		enabled = *p.Enabled
	}
	if enabled != s.Enabled() || (enabled && changed) {
		if err := next.reschedule(enabled, after); err != nil {
			return Replacement{}, err
		}
	}
	return Replacement{expectedRevision: s.revision, state: next}, nil
}

func (r Recurrence) patched(cron, timeZone *string) (Recurrence, bool, error) {
	nextCron, nextZone := r.Cron(), r.TimeZone()
	if cron != nil {
		nextCron = *cron
	}
	if timeZone != nil {
		nextZone = *timeZone
	}
	if nextCron == r.Cron() && nextZone == r.TimeZone() {
		return r, false, nil
	}
	recurrence, err := newRecurrence(nextCron, nextZone)
	return recurrence, err == nil, err
}
