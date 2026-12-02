package runtimebinding

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (r *Connection) GetSession(ctx context.Context, sessionID string) (conversation.SessionSnapshot, error) {
	snapshot, err := r.readSessionSnapshot(ctx, sessionID)
	if err != nil {
		return conversation.SessionSnapshot{}, err
	}
	return projectSessionSnapshot(snapshot)
}

func (r *Connection) ReadSessionTranscript(ctx context.Context, sessionID string) (conversation.SessionSnapshot, error) {
	snapshot, err := r.readSessionSnapshot(ctx, sessionID)
	if err != nil {
		return conversation.SessionSnapshot{}, err
	}
	if err := r.readEarlierItems(ctx, snapshot); err != nil {
		return conversation.SessionSnapshot{}, err
	}
	return projectSessionSnapshot(snapshot)
}

func (r *Connection) readSessionSnapshot(ctx context.Context, sessionID string) (*protocol.SessionSnapshot, error) {
	request := protocol.GetSessionSnapshotRequest{
		SessionID: sessionID, IncludeDescendants: r.profile.Supports(protocol.FeatureChildRuns),
	}
	if err := protocol.ValidateWireTree(request); err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}
	snapshot, err := r.client.GetSessionSnapshot(ctx, request, r.callOptions())
	if err != nil {
		return nil, classifyError(err)
	}
	if err := r.validateSessionSnapshot(sessionID, snapshot); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func (r *Connection) validateSessionSnapshot(sessionID string, snapshot *protocol.SessionSnapshot) error {
	if snapshot == nil {
		return runtimeContractViolation("get session snapshot returned nil")
	}
	if snapshot.Session.ID != sessionID {
		return runtimeContractViolation("session snapshot returned session %q for %q", snapshot.Session.ID, sessionID)
	}
	planEnabled := r.profile.Supports(protocol.FeaturePlan)
	if planEnabled && snapshot.Plan == nil {
		return runtimeContractViolation("get session snapshot omitted plan while the plan feature is enabled")
	}
	if !planEnabled && snapshot.Plan != nil {
		return runtimeContractViolation("get session snapshot returned plan while the plan feature is disabled")
	}
	if !r.profile.Supports(protocol.FeatureGoals) && snapshot.Goal != nil {
		return runtimeContractViolation("get session snapshot returned goal while the goals feature is disabled")
	}
	return nil
}

func (r *Connection) readEarlierItems(ctx context.Context, snapshot *protocol.SessionSnapshot) error {
	if snapshot.BeforeItems == "" {
		return nil
	}
	captured := make(map[string]protocol.Item, len(snapshot.Items))
	for _, item := range snapshot.Items {
		captured[item.ID] = item
	}
	runsByID := make(map[string]protocol.RunRef, len(snapshot.Runs))
	for _, run := range snapshot.Runs {
		runsByID[run.ID] = run
	}
	var history []protocol.Item
	for cursor := snapshot.BeforeItems; cursor != ""; {
		page, err := r.client.ListItems(ctx, protocol.ListItemsRequest{
			Scope: protocol.ItemListScope{Type: protocol.ItemScopeSession, SessionID: snapshot.Session.ID},
			Order: protocol.ItemOrderDesc, PageQuery: protocol.PageQuery{Cursor: cursor},
		}, r.callOptions())
		if err != nil {
			return classifyError(err)
		}
		for _, run := range page.Runs {
			if _, shown := runsByID[run.ID]; !shown {
				runsByID[run.ID] = run
			}
		}
		for _, item := range page.Data {
			if current, ok := captured[item.ID]; ok {
				item = current
				delete(captured, item.ID)
			}
			history = append(history, item)
		}
		cursor = page.NextCursor
	}
	slices.Reverse(history)
	for _, item := range snapshot.Items {
		if _, found := captured[item.ID]; found {
			history = append(history, item)
		}
	}
	snapshot.Items, snapshot.BeforeItems = history, ""
	snapshot.Runs = slices.SortedFunc(maps.Values(runsByID), func(first, second protocol.RunRef) int {
		return cmp.Or(first.CreatedAt.Compare(second.CreatedAt), cmp.Compare(first.ID, second.ID))
	})
	return nil
}

func (r *Connection) subscribeSnapshot(ctx context.Context, input conversation.SubscribeRun) (conversation.SegmentStream, error) {
	streamCtx, release := context.WithCancel(ctx)
	stream, snapshot, err := r.subscribeRun(streamCtx, input)
	if err != nil {
		release()
		return conversation.SegmentStream{}, err
	}
	if err := r.validateSessionSnapshot(input.SessionID, snapshot); err != nil {
		release()
		return conversation.SegmentStream{}, err
	}
	projected, err := projectSessionSnapshot(snapshot)
	if err != nil {
		release()
		return conversation.SegmentStream{}, err
	}
	stream.Snapshot = &projected
	events := stream.Events
	stream.Events = func(yield func(conversation.RunEvent, error) bool) {
		defer release()
		events(yield)
	}
	return stream, nil
}

func projectSessionSnapshot(read *protocol.SessionSnapshot) (conversation.SessionSnapshot, error) {
	snapshot, err := projectSnapshot(read)
	if err == nil {
		err = snapshot.Validate()
	}
	if err != nil {
		return conversation.SessionSnapshot{}, runtimeContractViolation("session %s snapshot projection is invalid: %v", read.Session.ID, err)
	}
	return snapshot, nil
}

func projectSnapshot(read *protocol.SessionSnapshot) (conversation.SessionSnapshot, error) {
	snapshot := conversation.SessionSnapshot{
		Session:     projectSession(read.Session),
		Transcript:  make([]conversation.Block, 0, len(read.Items)),
		BeforeItems: read.BeforeItems,
	}
	for _, value := range read.Items {
		block, projectItemErr := projectItem(value)
		if projectItemErr != nil {
			return conversation.SessionSnapshot{}, projectItemErr
		}
		snapshot.Transcript = append(snapshot.Transcript, block)
	}
	snapshot.Runs = make([]conversation.Run, 0, len(read.Runs))
	for _, value := range read.Runs {
		run, projectRunErr := projectRun(value)
		if projectRunErr != nil {
			return conversation.SessionSnapshot{}, projectRunErr
		}
		snapshot.Runs = append(snapshot.Runs, run)
	}
	if read.Plan != nil {
		plan, err := projectPlan(read.Plan)
		if err != nil {
			return conversation.SessionSnapshot{}, err
		}
		snapshot.Plan = plan
	}
	if read.Goal != nil {
		projected := cloneGoal(*read.Goal)
		snapshot.Goal = &projected
	}
	if active, ok := snapshot.ActiveRun(); ok && active.Status == protocol.RunStatusWaiting {
		if len(read.Interrupts) != 1 {
			return conversation.SessionSnapshot{}, fmt.Errorf("waiting run %s has %d pending interrupt sets", active.ID, len(read.Interrupts))
		}
		set := read.Interrupts[0]
		if set.SessionID != snapshot.Session.ID {
			return conversation.SessionSnapshot{}, fmt.Errorf("waiting run %s has a pending interrupt set for session %s", active.ID, set.SessionID)
		}
		if set.RootRunID != active.ID {
			return conversation.SessionSnapshot{}, fmt.Errorf("waiting run %s has a pending interrupt set for root %s", active.ID, set.RootRunID)
		}
		interrupts, err := projectInterrupts(set.Interrupts)
		if err != nil {
			return conversation.SessionSnapshot{}, err
		}
		snapshot.Interrupts = interrupts
	} else if len(read.Interrupts) != 0 {
		return conversation.SessionSnapshot{}, fmt.Errorf("session %s has interrupts without a waiting root run", snapshot.Session.ID)
	}
	return snapshot, nil
}
