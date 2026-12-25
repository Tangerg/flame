package runs

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

type openTool struct {
	callID            string
	sourceCallID      string
	effect            toolcontract.Effect
	modelCallSequence uint64
	toolCallIndex     uint32
	item              transcript.Item
	attemptInvocation transcript.ToolInvocation
	// Zero until the Tool runs.
	attemptStartedAt time.Time
}

func (t *openTool) startedAs(start ToolCallStarted) bool {
	call, _ := t.item.ToolCall()
	return t.modelCallSequence == start.ModelCallSequence && t.toolCallIndex == start.ToolCallIndex &&
		t.sourceCallID == start.SourceCallID && t.effect == start.Effect && call.Invocation.MatchesSource(start.ToolName, start.Source, start.SourceFingerprint) &&
		t.attemptInvocation.Input.Equal(start.Input)
}

type toolPosition struct {
	modelCallSequence uint64
	toolCallIndex     uint32
}

func (r *reducer) prepareToolCall(prepared ToolCallPrepared) (reduction, error) {
	if err := prepared.Caller.Validate(); err != nil {
		return reduction{}, err
	}
	caller := prepared.Caller.Snapshot()
	if caller.Invocation.ID != prepared.Start.CallID || !prepared.Start.MatchesCapturedRef(caller.Tool) {
		return reduction{}, fmt.Errorf("%w: prepared Tool caller differs from execution", errExecutorContract)
	}
	prepared.Start.Source = caller.Tool
	out, err := r.startToolCall(prepared.Start)
	if err != nil {
		return reduction{}, err
	}
	out.commit.ToolInvocations[0].Caller = new(prepared.Caller)
	out.commit.ExecutionContext = new(prepared.Context.Clone())
	return out, nil
}

func (r *reducer) adoptToolAttempt(started ToolCallStarted, attempt OpenToolInvocation) error {
	if attempt.CallID != started.CallID || r.resume.callItems[started.CallID].ID() != attempt.ItemID ||
		attempt.SourceCallID != started.SourceCallID || attempt.Effect != started.Effect ||
		attempt.SessionID != r.cfg.Opened.SessionID() {
		return fmt.Errorf("%w: restored Tool attempt %q differs from its durable Item", errExecutorContract, started.CallID)
	}
	ref, err := r.openToolCall(started)
	if err != nil {
		return err
	}
	ref.attemptStartedAt = attempt.StartedAt
	delete(r.restoredToolAttempts, started.CallID)
	return nil
}

func (r *reducer) startToolCall(started ToolCallStarted) (reduction, error) {
	ref, err := r.openToolCall(started)
	if err != nil {
		return reduction{}, fmt.Errorf("%w: tool call start: %w", errExecutorContract, err)
	}
	ref.attemptStartedAt = r.now()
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
		CallID: t.callID, SourceCallID: t.sourceCallID, Effect: t.effect, ItemID: t.item.ID(), SegmentID: segmentID,
		State: state, StartedAt: t.attemptStartedAt, FinishedAt: finishedAt,
	}
}

func (r *reducer) takeTools() []*openTool {
	ordered := slices.SortedFunc(maps.Values(r.tools), func(a, b *openTool) int {
		if byModelCall := cmp.Compare(a.modelCallSequence, b.modelCallSequence); byModelCall != 0 {
			return byModelCall
		}
		return cmp.Compare(a.toolCallIndex, b.toolCallIndex)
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
		failure := unansweredToolCall(ending, ref.effect, unknownCalls[ref.callID])
		settlement, err := ref.item.FailToolCall(ref.attemptInvocation, nil, failure, ref.attemptStartedAt, finishedAt)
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
	if start.ModelCallSequence == 0 {
		return reduction{}, errors.New("runs: result publication requires model attribution")
	}
	exact := result.Publication.ModelResult
	if exact.ID != start.SourceCallID || exact.Name != start.ToolName {
		return reduction{}, errors.New("runs: model-attributed Tool result differs from its source call")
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
		ref, err = r.openToolCall(start)
		if err != nil {
			return reduction{}, fmt.Errorf("%w: tool call start: %w", errExecutorContract, err)
		}
		state = ToolInvocationRefused
	}
	finishedAt := r.now()
	if err := r.completeTool(&out, ref, result.Presentation, finishedAt); err != nil {
		return reduction{}, fmt.Errorf("%w: tool call end: %w", errExecutorContract, err)
	}
	delete(r.tools, ref.callID)
	out.commit.ToolInvocations = []ToolInvocationCommit{{
		ToolAttempt: ref.attempt(r.cfg.Opened.ActiveSegmentID(), state, finishedAt),
		Publication: &result.Publication,
	}}
	return out, nil
}
