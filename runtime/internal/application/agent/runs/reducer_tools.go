package runs

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// Once admitted, an open call is immutable across speculative reductions.
type openTool struct {
	start     ToolCallStarted
	item      transcript.Item
	startedAt time.Time
}

func (t *openTool) startedAs(start ToolCallStarted) bool {
	return t.start.ComparePosition(start) == 0 && t.start.SourceCallID == start.SourceCallID &&
		t.start.Effect == start.Effect && t.start.invocation().Equal(start.invocation())
}

func (r *reducer) prepareToolCall(prepared ToolCallPrepared) (reduction, error) {
	if err := prepared.validate(); err != nil {
		return reduction{}, fmt.Errorf("%w: %w", errExecutorContract, err)
	}
	out, err := r.startToolCall(prepared.Start)
	if err != nil {
		return reduction{}, err
	}
	out.commit.ToolInvocations[0].Caller = new(prepared.Caller)
	out.commit.ExecutionContext = new(prepared.Context.Clone())
	return out, nil
}

func (r *reducer) adoptToolAttempt(started ToolCallStarted, attempt OwnedToolAttempt) error {
	if attempt.CallID != started.CallID || r.resume.callItems[started.CallID].ID() != attempt.ItemID ||
		attempt.SourceCallID != started.SourceCallID || attempt.Effect != started.Effect ||
		attempt.SessionID != r.cfg.Opened.SessionID() {
		return fmt.Errorf("%w: restored tool attempt %q differs from its durable item", errExecutorContract, started.CallID)
	}
	ref, err := r.newToolCall(started)
	if err != nil {
		return err
	}
	ref.startedAt = attempt.StartedAt
	r.tools[started.CallID] = ref
	delete(r.restoredToolAttempts, started.CallID)
	return nil
}

func (r *reducer) startToolCall(started ToolCallStarted) (reduction, error) {
	ref, err := r.newToolCall(started)
	if err != nil {
		return reduction{}, fmt.Errorf("%w: tool call start: %w", errExecutorContract, err)
	}
	ref.startedAt = r.now()
	r.tools[started.CallID] = ref
	out := r.durable()
	commit := out.commit
	commit.Items = []ItemWrite{{item: ref.item}}
	commit.ToolInvocations = []ToolInvocationCommit{{
		ToolAttempt: ref.attempt(commit.SegmentID, ToolInvocationStarted, time.Time{}),
	}}
	return out, nil
}

func (t *openTool) attempt(segmentID identity.SegmentID, state ToolInvocationState, finishedAt time.Time) ToolAttempt {
	return ToolAttempt{
		CallID: t.start.CallID, SourceCallID: t.start.SourceCallID, Effect: t.start.Effect, ItemID: t.item.ID(), SegmentID: segmentID,
		State: state, StartedAt: t.startedAt, FinishedAt: finishedAt,
	}
}

func (r *reducer) takeTools() []*openTool {
	ordered := slices.SortedFunc(maps.Values(r.tools), func(a, b *openTool) int {
		return a.start.ComparePosition(b.start)
	})
	clear(r.tools)
	return ordered
}

func (r *reducer) abandonTools(out *reduction, ending run.Ending, unknownCalls map[string]string) error {
	for _, drained := range r.resume.remainingDrainedTools() {
		item := r.resume.callItems[drained.CallID]
		settlement, err := item.AbandonToolCall(tool.Failure{Kind: tool.FailureCanceled}, r.now())
		if err != nil {
			return fmt.Errorf("abandon resumed tool call %q: %w", drained.CallID, err)
		}
		r.settleItem(out, settlement, nil)
		delete(r.resume.callItems, drained.CallID)
	}
	for _, ref := range r.takeTools() {
		finishedAt := r.now()
		failure := unansweredToolCall(ending, ref.start.Effect, unknownCalls[ref.start.CallID])
		settlement, err := ref.item.FailToolCall(ref.start.invocation(), nil, failure, ref.startedAt, finishedAt)
		if err != nil {
			return err
		}
		r.settleItem(out, settlement, nil)
		out.commit.ToolInvocations = append(out.commit.ToolInvocations, ToolInvocationCommit{
			ToolAttempt: ref.attempt(r.cfg.Opened.ActiveSegmentID(), ToolInvocationIncomplete, finishedAt),
		})
	}
	return nil
}

func (r *reducer) finishToolResult(result ToolResultCommitted) (reduction, error) {
	start := result.Start
	exact := result.Publication.ModelResult
	if exact.ID != start.SourceCallID || exact.Name != start.ToolName {
		return reduction{}, errors.New("runs: model-attributed tool result differs from its source call")
	}

	out := r.durable()
	state := ToolInvocationCompleted
	ref, started := r.tools[start.CallID]
	if started {
		if !ref.startedAs(start) {
			return reduction{}, errors.New("runs: result publication differs from its open call")
		}
	} else {
		var err error
		ref, err = r.newToolCall(start)
		if err != nil {
			return reduction{}, fmt.Errorf("%w: tool call start: %w", errExecutorContract, err)
		}
		state = ToolInvocationRefused
	}
	finishedAt := r.now()
	if err := r.completeTool(&out, ref, result.Presentation, finishedAt); err != nil {
		return reduction{}, fmt.Errorf("%w: tool call end: %w", errExecutorContract, err)
	}
	delete(r.tools, start.CallID)
	out.commit.ToolInvocations = []ToolInvocationCommit{{
		ToolAttempt: ref.attempt(r.cfg.Opened.ActiveSegmentID(), state, finishedAt),
		Publication: &result.Publication,
	}}
	return out, nil
}
