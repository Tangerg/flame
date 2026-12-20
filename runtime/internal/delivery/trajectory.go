package delivery

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/pagination"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const SessionsTrajectory Name = "trajectory.list"

func registerSessionTrajectory(registry *Registry) {
	registry.query(MethodMeta{
		Name: SessionsTrajectory, GoName: "ListSessionTrajectory",
		Materializes:    []Name{RunsList, ItemsList, modelInvocationsList, modelInvocationsEndpoints},
		Errors:          []string{protocol.ErrSessionNotFound.Error()},
		CapabilityRules: descendantsRequireChildRuns(includeDescendantsParameter),
	}, func(service interface {
		ListSessionTrajectory(context.Context, protocol.ListSessionTrajectoryRequest) (*protocol.Page[protocol.TrajectoryEntry], error)
	}, ctx context.Context, request protocol.ListSessionTrajectoryRequest) (*protocol.Page[protocol.TrajectoryEntry], error) {
		return service.ListSessionTrajectory(ctx, request)
	})
}

func (s *Handler) ListSessionTrajectory(ctx context.Context, in protocol.ListSessionTrajectoryRequest) (*protocol.Page[protocol.TrajectoryEntry], error) {
	sessionID, parseErr := sessionParameter(in.SessionID)
	if parseErr != nil {
		return nil, parseErr
	}
	limit, err := pagination.ParseLimit(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	page, err := s.queries.ListTrajectoryPage(ctx, sessionID, in.IncludeDescendants, in.Cursor, limit)
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	entries := make([]protocol.TrajectoryEntry, 0, len(page.Rows))
	for _, row := range page.Rows {
		entry, err := s.presentTrajectoryEntry(ctx, row)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return protocol.NewPageWithCursor(entries, page.NextCursor), nil
}

func (s *Handler) presentTrajectoryEntry(ctx context.Context, row sessions.TrajectoryEntry) (protocol.TrajectoryEntry, error) {
	entry := protocol.TrajectoryEntry{OccurredAt: row.Position().OccurredAt}
	switch source := row.(type) {
	case sessions.TrajectoryRun:
		entry.Type, entry.Run = protocol.TrajectoryEntryRun, new(presentRun(source.Run))
	case sessions.TrajectoryModel:
		model, err := presentModelInvocation(source.RunID, source.Invocation)
		if err != nil {
			return protocol.TrajectoryEntry{}, err
		}
		entry.Type, entry.Model = protocol.TrajectoryEntryModel, &model
	case sessions.TrajectoryEndpoint:
		value, err := presentModelEndpoint(source.Observation)
		if err != nil {
			return protocol.TrajectoryEntry{}, err
		}
		entry.Type, entry.Endpoint = protocol.TrajectoryEntryEndpoint, &value
	case sessions.TrajectoryItem:
		value, err := s.publicItem(ctx, source.Item)
		if err != nil {
			return protocol.TrajectoryEntry{}, err
		}
		entry.Type, entry.Item = protocol.TrajectoryEntryItem, &value
	default:
		return protocol.TrajectoryEntry{}, fmt.Errorf("delivery: unknown trajectory source %T", source)
	}
	return entry, nil
}
