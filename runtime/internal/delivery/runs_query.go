package delivery

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) runQuery(ctx context.Context, id identity.RunID) sessions.RunQuery {
	return sessions.RunQuery{ID: id, AllowChildRun: s.requestCanUseFeature(ctx, protocol.FeatureChildRuns)}
}

func wireRunAccessError(err error) error {
	switch {
	case errors.Is(err, runs.ErrRunNotFound):
		return protocol.ErrRunNotFound
	case errors.Is(err, runs.ErrChildRunNotAllowed):
		return capabilityGap(run.Capabilities{ChildRuns: true})
	default:
		return err
	}
}

func (s *Handler) GetRun(ctx context.Context, in protocol.GetRunRequest) (*protocol.RunRef, error) {
	runID, err := runParameter(in.RunID)
	if err != nil {
		return nil, err
	}
	run, err := s.queries.Run(ctx, s.runQuery(ctx, runID))
	if err != nil {
		return nil, wireRunAccessError(err)
	}
	ref := presentRun(run)
	return &ref, nil
}

var runCommandOperations = wireVocabulary[runs.CommandOperation, protocol.RunCommandOperation]{
	{runs.CommandStartOpening, protocol.RunCommandStart},
	{runs.CommandResumeOpening, protocol.RunCommandResume},
	{runs.CommandSteerInput, protocol.RunCommandSteer},
}

// A start lookup that carries its request must match the accepted request
// exactly; a different request under the same key is a conflict.
func checkStartAcceptanceReplay(ctx context.Context, request protocol.StartRunRequest, accepted runs.CommandAcceptance) error {
	capabilities, _ := clientCapabilitiesFrom(ctx)
	fingerprint, err := runCommandFingerprint(RunsStart, request, capabilities)
	if err != nil {
		return err
	}
	if accepted.Fingerprint != fingerprint {
		return protocol.ErrIdempotencyConflict
	}
	return nil
}

func (s *Handler) GetRunAcceptance(ctx context.Context, in protocol.GetRunAcceptanceRequest) (*protocol.RunAcceptance, error) {
	if in.Namespace != s.idempotency.Namespace {
		return nil, protocol.ErrIdempotencyStoreMismatch
	}
	requested, known := runCommandOperations.domain(in.Operation)
	if !known || (in.Request != nil && requested != runs.CommandStartOpening) {
		return nil, protocol.ErrInvalidParams
	}
	commandKey := operation.ScopedKey(ctx, in.Key)
	record, err := s.runs.LookupCommandAcceptance(ctx, commandKey)
	if err != nil {
		return nil, err
	}
	accepted, found := record.Accepted()
	if record.Foreign() || (found && accepted.Operation != requested) {
		return nil, protocol.ErrIdempotencyConflict
	}
	if !found {
		return &protocol.RunAcceptance{Type: protocol.RunAcceptanceNotRecorded}, nil
	}
	if in.Request != nil {
		if err := checkStartAcceptanceReplay(ctx, *in.Request, accepted); err != nil {
			return nil, err
		}
	}
	return presentRunAcceptance(accepted, record.RetainsMaterial()), nil
}

func presentRunAcceptance(accepted runs.CommandAcceptance, materialRetained bool) *protocol.RunAcceptance {
	state := protocol.RunAcceptanceRetired
	if materialRetained {
		state = protocol.RunAcceptanceAccepted
	}
	response := &protocol.RunAcceptance{
		Type: state, RunID: accepted.RunID.String(),
		SegmentID: accepted.SegmentID.String(), SessionID: accepted.SessionID.String(),
		UserItemID: accepted.UserItemID.String(),
	}
	response.Input = presentInput(accepted.SteerInput)
	return response
}

func (s *Handler) ListRuns(ctx context.Context, in protocol.ListRunsRequest) (*protocol.Page[protocol.RunRef], error) {
	sessionID, parseErr := optionalSessionParameter(in.SessionID)
	if parseErr != nil {
		return nil, parseErr
	}
	limit, err := pagination.ParseLimit(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	statuses, err := runStatusesFromWire(in.Statuses)
	if err != nil {
		return nil, err
	}
	page, err := s.queries.ListRunPage(ctx, sessions.RunPageFilter{
		SessionID:          sessionID,
		Statuses:           statuses,
		IncludeDescendants: in.IncludeDescendants,
	}, in.Cursor, limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	out := make([]protocol.RunRef, 0, len(page.Rows))
	for _, run := range page.Rows {
		out = append(out, presentRun(run))
	}
	return protocol.NewPageWithCursor(out, page.NextCursor), nil
}

// Go's decoder puts any string into a named string type, so an unknown value must
// be refused rather than dropped, which would silently widen the page.
func runStatusesFromWire(statuses []protocol.RunStatus) ([]run.State, error) {
	out := make([]run.State, 0, len(statuses))
	for _, status := range statuses {
		switch status {
		case protocol.RunStatusRunning:
			out = append(out, run.Running)
		case protocol.RunStatusWaiting:
			out = append(out, run.Waiting)
		case protocol.RunStatusFinished:
			out = append(out, run.Finished)
		default:
			return nil, protocol.NewFailure(protocol.ErrInvalidParams, fmt.Sprintf("statuses contains unknown run status %q", status))
		}
	}
	return out, nil
}

func (s *Handler) ListInterrupts(ctx context.Context, in protocol.ListInterruptsRequest) (*protocol.Page[protocol.PendingInterruptSet], error) {
	sessionID, parseErr := optionalSessionParameter(in.SessionID)
	if parseErr != nil {
		return nil, parseErr
	}
	limit, err := pagination.ParseLimit(in.Limit)
	if err != nil {
		return nil, wireInterruptPageError(wirePageError(err))
	}
	caller, err := s.negotiateCapabilities(ctx)
	if err != nil {
		return nil, err
	}
	rootRunID, err := wireIdentity("rootRunId", in.RootRunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	page, err := s.queries.ListPendingInterruptPage(ctx, sessionID, rootRunID, caller, in.Cursor, limit)
	if err != nil {
		return nil, wireInterruptPageError(wirePageError(err))
	}
	out := make([]protocol.PendingInterruptSet, 0, len(page.Rows))
	for _, set := range page.Rows {
		presented := protocol.PendingInterruptSet{
			RootRunID:  set.Pending.Root().RunID.String(),
			SessionID:  set.SessionID.String(),
			Interrupts: presentInterrupts(set.Interrupts),
			CreatedAt:  set.Pending.CreatedAt,
		}
		if err := protocol.ValidateWireTree(presented); err != nil {
			return nil, fmt.Errorf("present pending interrupt set %q: %w", set.Pending.Root().RunID, err)
		}
		out = append(out, presented)
	}
	return protocol.NewPageWithCursor(out, page.NextCursor), nil
}

func wireInterruptPageError(err error) error {
	if uncovered, ok := errors.AsType[*run.InsufficientCapabilitiesError](err); ok {
		return capabilityGap(uncovered.Missing)
	}
	switch {
	case errors.Is(err, transcript.ErrNotRoot):
		return protocol.NewFailure(protocol.ErrRunNotRoot, err.Error(), err)
	default:
		return err
	}
}

func (s *Handler) SubscribeRun(ctx context.Context, in protocol.SubscribeRunRequest) (*protocol.SubscribeRunResponse, iter.Seq2[protocol.RunEvent, error], error) {
	caller, err := s.negotiateCapabilities(ctx)
	if err != nil {
		return nil, nil, err
	}
	segmentID, err := wireIdentity(segmentIDField, in.SegmentID, identity.ParseSegment)
	if err != nil {
		return nil, nil, err
	}
	runID, err := runParameter(in.RunID)
	if err != nil {
		return nil, nil, err
	}
	target := runs.SubscriptionTarget{RunID: runID, SegmentID: segmentID, CallerCapabilities: caller}
	cursor := strings.TrimPrefix(afterEventIDFrom(ctx), protocol.IDPrefixEvent)
	if in.Snapshot != nil && cursor != "" {
		return nil, nil, protocol.NewFailure(protocol.ErrInvalidParams, "snapshot subscription cannot replay a cursor")
	}
	var snapshot *protocol.SessionSnapshot
	attached, err := s.attachRunObservation(ctx, runID.String(), func() (runs.Subscription, error) {
		if in.Snapshot == nil {
			return s.runStreams.Subscribe(ctx, target, cursor)
		}
		return s.runStreams.SubscribeSnapshot(ctx, target, func(ctx context.Context, sessionID identity.SessionID) error {
			var readErr error
			snapshot, readErr = s.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{
				SessionID: sessionID.String(), IncludeDescendants: true, ItemReadWindow: *in.Snapshot,
			})
			return readErr
		})
	})
	if err != nil {
		return nil, nil, wireLiveSegmentError(err)
	}
	var head *string
	if attached.HeadCursor != "" {
		framed := protocol.IDPrefixEvent + attached.HeadCursor
		head = &framed
	}
	return &protocol.SubscribeRunResponse{
		RunID: in.RunID, SegmentID: attached.Record.SegmentID.String(), HeadEventID: head, Snapshot: snapshot,
	}, mapRunEvents(attached.Events), nil
}

func (s *Handler) attachRunObservation(ctx context.Context, runID string, attach func() (runs.Subscription, error)) (runs.Subscription, error) {
	attached, err := attach()
	if !errors.Is(err, runs.ErrSegmentRecovering) {
		return attached, err
	}
	watching, stop := context.WithCancel(ctx)
	defer stop()
	_, changes, err := s.SubscribeRuntime(watching, protocol.RuntimeSubscribeRequest{Topics: []protocol.RuntimeTopic{protocol.TopicRunsChanged}})
	if err != nil {
		return runs.Subscription{}, err
	}
	// The Segment may have become observable before the watcher registered.
	if attached, err := attach(); !errors.Is(err, runs.ErrSegmentRecovering) {
		return attached, err
	}
	for change, err := range changes {
		if err != nil {
			return runs.Subscription{}, err
		}
		if change.Type != protocol.RuntimeResync && len(change.RunIDs) != 0 && !slices.Contains(change.RunIDs, runID) {
			continue
		}
		if attached, err := attach(); !errors.Is(err, runs.ErrSegmentRecovering) {
			return attached, err
		}
	}
	if err := context.Cause(ctx); err != nil {
		return runs.Subscription{}, err
	}
	return runs.Subscription{}, errors.New("delivery: Run changes ended before the segment became observable")
}

func wireLiveSegmentError(err error) error {
	if uncovered, ok := errors.AsType[*run.InsufficientCapabilitiesError](err); ok {
		return capabilityGap(uncovered.Missing)
	}
	switch {
	case errors.Is(err, runs.ErrRunNotFound):
		return protocol.ErrRunNotFound
	case errors.Is(err, transcript.ErrNotRoot):
		return protocol.NewFailure(protocol.ErrRunNotRoot, err.Error(), err)
	case errors.Is(err, runs.ErrRunWaiting):
		return protocol.NewFailure(protocol.ErrRunWaiting, err.Error(), err)
	case errors.Is(err, runs.ErrRunFinished):
		return protocol.NewFailure(protocol.ErrRunFinished, err.Error(), err)
	case errors.Is(err, runs.ErrStaleSegment):
		return protocol.NewFailure(protocol.ErrStaleSegment, err.Error(), err)
	case errors.Is(err, runs.ErrSegmentRecovering):
		return protocol.NewFailure(protocol.ErrSessionBusy, "the active segment is recovering", err)
	case errors.Is(err, runs.ErrReplayCursorInvalid):
		return protocol.NewFailure(protocol.ErrReplayCursorInvalid, err.Error(), err)
	case errors.Is(err, runs.ErrReplayUnavailable):
		return protocol.NewFailure(protocol.ErrReplayUnavailable, err.Error(), err)
	default:
		return err
	}
}
