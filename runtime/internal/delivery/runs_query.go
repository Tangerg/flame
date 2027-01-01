package delivery

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func wireRunAccessError(err error) error {
	switch {
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, runs.ErrNotFound):
		return protocol.ErrNotFound
	default:
		return err
	}
}

func (h *handler) GetRun(ctx context.Context, in protocol.GetRunRequest) (*protocol.RunDetail, error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	runID, err := runParameter(in.RunID)
	if err != nil {
		return nil, err
	}
	detail, err := h.Queries.RunDetail(ctx, runID, sessionID, in.HistoryID)
	if err != nil {
		return nil, wireRunAccessError(err)
	}
	out := &protocol.RunDetail{
		Run:              h.presentRun(ctx, detail.RunRecord, h.RunStreams.ControlState(detail.Run)),
		Options:          protocol.RunSettings{GenerationParams: protocol.GenerationParams(detail.Generation())},
		LocalCallsUsed:   detail.LocalCallsUsed,
		Effects:          presentEffects(detail.UnknownOutcomes),
		RequiredFeatures: requiredRunFeatures(detail.Capabilities()), RequiredCount: detail.RequiredCount,
	}
	if detail.CallLimit > 0 {
		out.Options.MaxModelCalls = &detail.CallLimit
	}
	return out, nil
}

func (h *handler) ListRuns(ctx context.Context, in protocol.ListRunsRequest) (*protocol.Page[protocol.Run], error) {
	sessionID, parseErr := optionalSessionParameter(in.SessionID)
	if parseErr != nil {
		return nil, parseErr
	}
	root, err := wireIdentity("rootRunId", in.RootRunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	parent, err := wireIdentity("parentRunId", in.ParentRunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	limit, position, err := h.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	statuses, err := runStatusesFromWire(in.Status)
	if err != nil {
		return nil, err
	}
	page, err := h.Queries.ListRunPage(ctx, sessions.RunPageFilter{
		SessionID: sessionID, HistoryID: in.HistoryID, RootRunID: root, ParentRunID: parent,
		Statuses: statuses, IncludeChildren: in.IncludeChildren,
	}, position, limit)
	if errors.Is(err, sessions.ErrHistoryChanged) {
		return nil, protocol.ErrHistoryChanged
	}
	if err != nil {
		return nil, wirePageError(wireSessionError(err))
	}
	return protocol.NewPageWithCursor(h.presentRuns(ctx, page.Rows, h.runControls(page.Rows)), h.pageCursor(ctx, page.NextCursor)), nil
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

func wireLiveSegmentError(err error) error {
	if uncovered, ok := errors.AsType[*run.InsufficientCapabilitiesError](err); ok {
		return capabilityGap(uncovered.Missing)
	}
	switch {
	case errors.Is(err, runs.ErrNotFound):
		return protocol.ErrNotFound
	case errors.Is(err, transcript.ErrNotRoot):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	case errors.Is(err, runs.ErrWaiting):
		return protocol.NewFailure(protocol.ErrRunWaiting, err.Error(), err)
	case errors.Is(err, runs.ErrFinished):
		return protocol.NewFailure(protocol.ErrRunFinished, err.Error(), err)
	case errors.Is(err, runs.ErrStaleSegment):
		return protocol.NewFailure(protocol.ErrConditionStale, err.Error(), err)
	case errors.Is(err, run.ErrSessionBusy):
		return protocol.NewFailure(protocol.ErrSessionBusy, "the session is being compacted", err)
	case errors.Is(err, runs.ErrSegmentRecovering):
		return protocol.NewFailure(protocol.ErrUnavailable, "the run is recovering", err)
	default:
		return err
	}
}
