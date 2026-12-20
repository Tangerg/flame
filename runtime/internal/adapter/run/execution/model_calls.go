package execution

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type modelCalls struct {
	session *interactionSession
	member  runs.ExecutorMember
}

func (i *interactionSession) modelCallContext(ctx context.Context, member runs.ExecutorMember, owner string) context.Context {
	return executionctx.WithModelCalls(ctx, modelCalls{session: i, member: member}, owner)
}

func (m modelCalls) Start(ctx context.Context, id string, selection flamemodel.Selection) (func(context.Context, error) error, error) {
	if err := selection.ValidateExact(); err != nil {
		return nil, err
	}
	if err := m.session.commitFact(ctx, m.member, runs.ModelCallStarted{CallID: id, Requested: selection, Purpose: run.ModelIndependent}); err != nil {
		return nil, err
	}
	return func(ctx context.Context, cause error) error {
		publication, cancel := m.session.lifetime.publicationContext(ctx)
		defer cancel()
		source, found, err := m.session.modelEvidence.EndpointForCaller(publication, id)
		if err != nil {
			return err
		}
		if !found {
			if cause == nil {
				return errors.New("execution: independent model completion has no physical evidence")
			}
			return m.session.commitFact(publication, m.member, runs.ModelCallFailed{CallID: id})
		}
		record := source.Snapshot()
		if record.RunID.IsZero() || record.SegmentID.IsZero() || record.Invocation.Caller.ID != id || record.Invocation.SessionID != m.session.scope.SessionID || record.Invocation.Provider != selection.Provider() || record.Invocation.Model != selection.Model() {
			return errors.New("execution: independent model evidence differs from admitted call")
		}
		if cause != nil || !source.HasChatResponse() {
			return m.session.commitFact(publication, m.member, runs.ModelCallFailed{CallID: id, Endpoint: &source})
		}
		return m.session.commitFact(publication, m.member, runs.ModelCallCompleted{Endpoint: source})
	}, nil
}
