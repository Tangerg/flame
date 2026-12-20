package schedule

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/exactint"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type Patch struct {
	ProjectID      *string          `json:"projectId,omitzero" jsonschema_description:"Project the sessions start in, as project_id from schedules_list. An empty string starts them outside any project."`
	Title          *string          `json:"title,omitzero" jsonschema_description:"Short name for the schedule list. An empty string clears it."`
	Instructions   *string          `json:"instructions,omitzero" jsonschema_description:"Complete, self-contained instructions for each session."`
	CWD            *string          `json:"cwd,omitzero" jsonschema_description:"Existing working directory for the sessions. An empty string uses the default workspace."`
	ModelSelection flamemodel.Patch `json:"modelSelection,omitzero" jsonschema_description:"Model for the sessions. Set provider and model together, or both to empty strings for the default model."`
	Cron           *string          `json:"cron,omitzero" jsonschema_description:"Five-field cron expression read in time_zone, such as 0 9 * * 1-5 for 9:00 on weekdays."`
	TimeZone       *string          `json:"timeZone,omitzero" jsonschema_description:"IANA time zone for the cron expression, such as Asia/Shanghai."`
	Enabled        *bool            `json:"enabled,omitzero" jsonschema_description:"False pauses the schedule; true resumes it."`
}

type Replacement struct {
	expectedRevision exactint.Counter
	state            Schedule
}

func (r Replacement) ExpectedRevision() uint64 { return r.expectedRevision.Value() }
func (r Replacement) State() Schedule          { return r.state }

func (s Schedule) Edit(p Patch, workspaceID string, after time.Time) (Replacement, error) {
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
		next.workspaceID = workspaceID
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
