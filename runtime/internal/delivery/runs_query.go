package delivery

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"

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

func (s *Handler) GetRun(ctx context.Context, in protocol.GetRunRequest) (*protocol.RunDetail, error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	if in.HistoryID == "" {
		return nil, protocol.ErrInvalidParams
	}
	runID, err := runParameter(in.RunID)
	if err != nil {
		return nil, err
	}
	detail, err := s.queries.RunDetail(ctx, s.runQuery(ctx, runID), sessionID, in.HistoryID)
	if errors.Is(err, sessions.ErrHistoryChanged) {
		return nil, protocol.ErrHistoryChanged
	}
	if err != nil {
		return nil, wireRunAccessError(err)
	}
	work := s.presentWork(ctx, detail.RunRecord, s.runStreams.ControlState(detail.Run))
	metrics := detail.Metrics()
	out := &protocol.RunDetail{
		Run:       work,
		Options:   protocol.RunOptions{Model: &work.Model, GenerationParams: protocol.GenerationParams(detail.Generation())},
		Usage:     protocol.TokenUsage{Completeness: protocol.UsageUnknown},
		CallsUsed: detail.CallsUsed, Steps: metrics.Steps(), ActiveMS: strconv.FormatInt(metrics.ActiveDuration().Milliseconds(), 10),
		Effects:          presentEffects(detail.Run),
		RequiredFeatures: requiredRunFeatures(detail.Capabilities()), RequiredCount: detail.RequiredCount,
	}
	if detail.CallLimit > 0 {
		out.Options.MaxModelCalls = &detail.CallLimit
	}
	if tokens := detail.ContextTokens(); tokens > 0 {
		out.ContextTokens = strconv.FormatInt(tokens, 10)
	}
	if usage, reported := metrics.Usage(); reported {
		total := usage.Total()
		completeness := protocol.UsageComplete
		if metrics.Partial() {
			completeness = protocol.UsagePartial
		}
		out.Usage = presentTokenUsage(total.Tokens, completeness)
		if nano, known := total.Cost.NanoUSD(); known {
			out.Usage.Cost = new(presentUSD(nano))
		}
	}
	return out, nil
}

func requiredRunFeatures(value run.Capabilities) []string {
	required := make([]string, 0, 1+len(value.InterruptTypes))
	if value.ChildRuns {
		required = append(required, protocol.FeatureChildRuns)
	}
	for _, kind := range value.InterruptTypes {
		required = append(required, string(presentInterruptType(kind)))
	}
	return required
}

func presentEffects(value run.Run) []protocol.Effect {
	return itemEffects(value.UnresolvedEffects(), value.FinishedAt())
}
func itemEffects(effects []run.UnresolvedEffect, at time.Time) []protocol.Effect {
	out := make([]protocol.Effect, 0, len(effects))
	for _, effect := range effects {
		message := effect.Detail()
		if message == "" {
			message = effect.Reason()
		}
		if message == "" {
			message = "the external effect could not be confirmed"
		}
		out = append(out, protocol.Effect{
			ID: effect.EffectID(), Kind: "process", State: protocol.EffectUnknown,
			Subject: &protocol.Ref{Type: "process", ID: effect.ProcessID()}, UpdatedAt: at,
			Problem: &protocol.FailureData{Code: string(unresolvedCauses.mustWire(effect.Cause())), Message: message, Recovery: protocol.RecoverLookup},
		})
	}
	return out
}

func (s *Handler) ListRuns(ctx context.Context, in protocol.ListRunsRequest) (*protocol.Page[protocol.Run], error) {
	sessionID, parseErr := optionalSessionParameter(in.SessionID)
	if parseErr != nil {
		return nil, parseErr
	}
	if in.HistoryID != "" && sessionID.IsZero() {
		return nil, protocol.ErrInvalidParams
	}
	root, err := wireIdentity("rootRunId", in.RootRunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	parent, err := wireIdentity("parentRunId", in.ParentRunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	limit, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	statuses, err := runStatusesFromWire(in.Status)
	if err != nil {
		return nil, err
	}
	page, err := s.queries.ListRunPage(ctx, sessions.RunPageFilter{
		SessionID: sessionID, HistoryID: in.HistoryID, RootRunID: root, ParentRunID: parent,
		Statuses: statuses, IncludeChildren: in.IncludeChildren,
	}, in.Cursor, limit)
	if errors.Is(err, sessions.ErrHistoryChanged) {
		return nil, protocol.ErrHistoryChanged
	}
	if err != nil {
		return nil, wirePageError(wireSessionErr(err))
	}
	out := make([]protocol.Run, 0, len(page.Rows))
	for _, record := range page.Rows {
		out = append(out, s.presentWork(ctx, record, s.runStreams.ControlState(record.Run)))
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
