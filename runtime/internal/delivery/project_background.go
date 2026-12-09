package delivery

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	ProjectsGetBackground Name = "projects.background.get"
	ProjectsSetBackground Name = "projects.background.setPolicy"
)

func registerProjectBackground(registry *Registry) {
	registry.query(MethodMeta{Name: ProjectsGetBackground, GoName: "GetProjectBackground",
		Errors: []string{protocol.ErrProjectNotFound.Error()}},
		func(service interface {
			GetProjectBackground(context.Context, protocol.GetProjectRequest) (*protocol.ProjectBackgroundActivity, error)
		}, ctx context.Context, request protocol.GetProjectRequest) (*protocol.ProjectBackgroundActivity, error) {
			return service.GetProjectBackground(ctx, request)
		})
	registry.command(MethodMeta{Name: ProjectsSetBackground, GoName: "SetProjectBackgroundPolicy",
		Errors: []string{protocol.ErrProjectNotFound.Error(), protocol.ErrRevisionConflict.Error()}},
		func(service interface {
			SetProjectBackgroundPolicy(context.Context, protocol.SetProjectBackgroundPolicyRequest) (*protocol.ProjectBackgroundPolicy, error)
		}, ctx context.Context, request protocol.SetProjectBackgroundPolicyRequest) (*protocol.ProjectBackgroundPolicy, error) {
			return service.SetProjectBackgroundPolicy(ctx, request)
		}).withOwnedReplay(atomicReplay((interface {
		commitProjectBackground(context.Context, protocol.SetProjectBackgroundPolicyRequest, atomicOutcome) error
	}).commitProjectBackground))
}

func (s *Handler) GetProjectBackground(ctx context.Context, in protocol.GetProjectRequest) (*protocol.ProjectBackgroundActivity, error) {
	id, err := wireIdentity("projectId", in.ProjectID, identity.ParseProject)
	if err != nil {
		return nil, err
	}
	state, err := s.projects.Background(ctx, id)
	if err != nil {
		return nil, wireProjectErr(err)
	}
	recent := make([]protocol.ProjectBackgroundRun, 0, len(state.Recent))
	for _, item := range state.Recent {
		recent = append(recent, protocol.ProjectBackgroundRun{
			Source: protocol.BackgroundSource{
				BackgroundEvent:    protocol.BackgroundEvent{ProjectID: id.String(), Name: item.Name, ID: item.ID, Version: item.Version, Title: item.Title},
				ContributionSource: item.ContributionSource,
			},
			SessionID: item.SessionID, RunID: item.RunID, Status: item.Status, Outcome: item.Outcome, AdmittedAt: item.AdmittedAt,
		})
	}
	return &protocol.ProjectBackgroundActivity{
		Policy: presentBackgroundPolicy(state.Policy), Active: state.Active, Admitted: state.Admitted,
		DailyResetAt: state.DailyResetAt, Recent: recent,
	}, nil
}

func (s *Handler) SetProjectBackgroundPolicy(ctx context.Context, in protocol.SetProjectBackgroundPolicyRequest) (*protocol.ProjectBackgroundPolicy, error) {
	var saved project.BackgroundPolicy
	if err := s.setProjectBackground(ctx, in, operation.DirectReply(&saved)); err != nil {
		return nil, err
	}
	view := presentBackgroundPolicy(saved)
	return &view, nil
}

func (s *Handler) commitProjectBackground(ctx context.Context, in protocol.SetProjectBackgroundPolicyRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved project.BackgroundPolicy) ([]byte, error) {
		view := presentBackgroundPolicy(saved)
		return encodeAtomicResult(outcome.method, &view)
	})
	return outcome.settleRefusal(ctx, s.setProjectBackground(ctx, in, reply))
}

func (s *Handler) setProjectBackground(ctx context.Context, in protocol.SetProjectBackgroundPolicyRequest, complete operation.Reply[project.BackgroundPolicy]) error {
	id, err := wireIdentity("projectId", in.ProjectID, identity.ParseProject)
	if err != nil {
		return err
	}
	return wireProjectErr(s.projects.SetBackground(ctx, id, project.BackgroundPolicy(in.Policy), complete))
}

func presentBackgroundPolicy(value project.BackgroundPolicy) protocol.ProjectBackgroundPolicy {
	return protocol.ProjectBackgroundPolicy(value)
}
