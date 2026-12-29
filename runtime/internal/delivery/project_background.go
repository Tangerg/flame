package delivery

import (
	"context"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	ProjectsGetBackground Name = "projects.background"
	ProjectsSetBackground Name = "projects.setBackground"
)

func registerProjectBackground(registry *Registry) {
	registry.query(MethodMeta{Name: ProjectsGetBackground, GoName: "GetProjectBackground",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound}},
		(*handler).GetProjectBackground)
	registry.command[*protocol.BackgroundPolicy](MethodMeta{Name: ProjectsSetBackground, GoName: "SetProjectBackgroundPolicy",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrVersionConflict, protocol.ErrPolicyInvalid},
	}, atomicReplay((*handler).commitProjectBackground))
}

func (h *handler) GetProjectBackground(ctx context.Context, in protocol.GetBackgroundRequest) (*protocol.Background, error) {
	id, err := wireIdentity("projectId", in.ProjectID, identity.ParseProject)
	if err != nil {
		return nil, err
	}
	limit, position, err := h.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	state, err := h.Projects.Background(ctx, id, position, limit)
	if err != nil {
		return nil, wireProjectError(wirePageError(err))
	}
	recent := make([]protocol.BackgroundRun, 0, len(state.Recent.Rows))
	for _, item := range state.Recent.Rows {
		entry := protocol.BackgroundRun{
			Trigger: presentTrigger(item.BackgroundSource), Title: item.Title, SessionID: item.SessionID, RunID: item.RunID,
			Status: presentRunStatus(item.Status), AdmittedAt: item.AdmittedAt,
		}
		if item.Status.IsTerminal() {
			entry.Outcome = new(presentEnding(item.Ending))
		}
		recent = append(recent, entry)
	}
	return &protocol.Background{
		Policy: presentBackgroundPolicy(state.Policy), Active: state.Active, AdmittedToday: state.AdmittedToday,
		DailyResetAt: state.DailyResetAt, Recent: *protocol.NewPageWithCursor(recent, h.pageCursor(ctx, state.Recent.NextCursor)),
	}, nil
}

func (h *handler) commitProjectBackground(ctx context.Context, in protocol.SetBackgroundPolicyRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved project.BackgroundPolicy) ([]byte, error) {
		view := presentBackgroundPolicy(saved)
		return encodeAtomicResult(outcome.method, &view)
	})
	id, err := wireIdentity("projectId", in.ProjectID, identity.ParseProject)
	if err != nil {
		return err
	}
	revision, err := strconv.ParseInt(in.Policy.Version, 10, 64)
	if err != nil || revision < 0 || strconv.FormatInt(revision, 10) != in.Policy.Version {
		return protocol.ErrVersionConflict
	}
	policy := project.BackgroundPolicy{Revision: revision, Paused: in.Policy.Paused, MaxActive: in.Policy.MaxActive, MaxDailyRuns: in.Policy.MaxDailyRuns}
	var fields []protocol.FieldError
	if !policy.ValidMaxActive() {
		fields = append(fields, protocol.FieldError{Field: "/policy/maxActive", Detail: "invalid concurrent run limit"})
	}
	if !policy.ValidMaxDailyRuns() {
		fields = append(fields, protocol.FieldError{Field: "/policy/maxDailyRuns", Detail: "invalid daily run limit"})
	}
	if len(fields) > 0 {
		violations := &protocol.ConstraintError{Fields: fields}
		return protocol.NewFailure(protocol.ErrPolicyInvalid, violations.Error(), violations)
	}
	if policy.Validate() != nil {
		return protocol.ErrVersionConflict
	}
	return wireProjectError(h.Projects.SetBackground(ctx, id, policy, reply))
}

func presentBackgroundPolicy(value project.BackgroundPolicy) protocol.BackgroundPolicy {
	return protocol.BackgroundPolicy{Version: strconv.FormatInt(value.Revision, 10), Paused: value.Paused, MaxActive: value.MaxActive, MaxDailyRuns: value.MaxDailyRuns}
}
