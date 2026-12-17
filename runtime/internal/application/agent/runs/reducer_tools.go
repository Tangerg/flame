package runs

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	corechat "github.com/Tangerg/scope/core/chat"
)

func newToolInvocation(source tool.Ref, name, title string, arguments tool.Arguments, result *tool.Result) *transcript.ToolInvocation {
	return &transcript.ToolInvocation{
		Name:   name,
		Title:  title,
		Source: source,
		Input:  transcript.AdmittedInput(arguments),
		Result: result,
	}
}

type openTool struct {
	callID            string
	sourceCallID      string
	modelCallSequence uint64
	toolCallIndex     uint32
	item              transcript.Item
	attemptInvocation transcript.ToolInvocation
	attemptStartedAt  time.Time
	streamedOutput    bool
	finishedAt        time.Time
}

func (t *openTool) startedAs(start ToolCallStarted) bool {
	call, _ := t.item.ToolCall()
	return t.modelCallSequence == start.ModelCallSequence && t.toolCallIndex == start.ToolCallIndex &&
		t.sourceCallID == start.SourceCallID && call.Invocation.MatchesSource(start.ToolName, start.Source) &&
		t.attemptInvocation.Input.Equal(start.Input)
}

type toolPosition struct {
	modelCallSequence uint64
	toolCallIndex     uint32
}

func (r *reducer) prepareToolCall(prepared ToolCallPrepared) (factReduction, error) {
	if err := prepared.Caller.Validate(); err != nil {
		return factReduction{}, err
	}
	caller := prepared.Caller.Snapshot()
	if caller.Invocation.ID != prepared.Start.CallID || !prepared.Start.MatchesCapturedRef(caller.Tool) {
		return factReduction{}, fmt.Errorf("%w: prepared Tool caller differs from execution", errExecutorContract)
	}
	prepared.Start.Source = caller.Tool
	reduced, err := r.startToolCall(prepared.Start)
	if err != nil {
		return reduced, err
	}
	if len(reduced.toolInvocations) != 1 {
		return factReduction{}, fmt.Errorf("%w: prepared Tool has no invocation", errExecutorContract)
	}
	reduced.toolInvocations[0].Caller = new(prepared.Caller)
	reduced.executionContext = new(prepared.Context.Clone())
	return reduced, nil
}

func (r *reducer) adoptToolAttempt(started ToolCallStarted, attempt OpenToolInvocation) error {
	if r.resume == nil || attempt.CallID != started.CallID || r.resume.callItems[started.CallID].ID() != attempt.ItemID ||
		attempt.SessionID != r.cfg.Opened.SessionID() || started.ModelCallSequence == 0 {
		return fmt.Errorf("%w: restored Tool attempt %q differs from its durable Item", errExecutorContract, started.CallID)
	}
	ref, _, err := r.toolStart(started)
	if err != nil {
		return err
	}
	ref.attemptStartedAt = attempt.StartedAt
	delete(r.restoredToolAttempts, started.CallID)
	return nil
}

func (r *reducer) startToolCall(started ToolCallStarted) (factReduction, error) {
	ref, events, err := r.toolStart(started)
	if err != nil {
		return factReduction{}, fmt.Errorf("%w: tool call start: %w", errExecutorContract, err)
	}
	reduced := factReduction{events: events, items: []transcript.Item{ref.item}}
	if ref.modelCallSequence > 0 {
		reduced.toolInvocations = []ToolInvocationCommit{{
			ToolAttempt: ref.attempt(r.cfg.Opened.ActiveSegmentID(), ToolInvocationStarted),
		}}
	}
	return reduced, nil
}

func (t *openTool) attempt(segmentID identity.SegmentID, state ToolInvocationState) ToolAttempt {
	return ToolAttempt{
		CallID: t.callID, ItemID: t.item.ID(), SegmentID: segmentID,
		State: state, StartedAt: t.attemptStartedAt, FinishedAt: t.finishedAt,
	}
}

func closedToolInvocationCommits(segmentID identity.SegmentID, tools []*openTool) []ToolInvocationCommit {
	commits := make([]ToolInvocationCommit, 0, len(tools))
	for _, ref := range tools {
		if ref == nil || ref.modelCallSequence == 0 || ref.finishedAt.IsZero() {
			continue
		}
		commits = append(commits, ToolInvocationCommit{ToolAttempt: ref.attempt(segmentID, ToolInvocationIncomplete)})
	}
	return commits
}

func (r *reducer) abandonUnconsumedResumeTools() ([]reduction, error) {
	if r.resume == nil {
		return nil, nil
	}
	remaining := r.resume.remainingDrainedTools()
	events := make([]reduction, 0, len(remaining))
	for _, drained := range remaining {
		resumed := r.resume.callItems[drained.CallID]
		ref := &openTool{
			callID:       drained.CallID,
			sourceCallID: drained.SourceCallID,
			item:         resumed,
		}
		completed, err := r.abandonUnstartedToolItem(ref)
		if err != nil {
			return nil, err
		}
		events = append(events, completed)
		r.resume.consumeToolCall(drained.CallID)
	}
	return events, nil
}

func (r *reducer) finishToolResult(result ToolResultCommitted) (factReduction, error) {
	start := result.Start
	if start.ModelCallSequence == 0 {
		return factReduction{}, errors.New("runs: result publication requires model attribution")
	}
	exact := result.Publication.ModelResult
	if exact.ID != start.SourceCallID || exact.Name != start.ToolName {
		return factReduction{}, errors.New("runs: model-attributed Tool result differs from its source call")
	}

	var reduced factReduction
	ref, open := r.tools.get(start.CallID)
	if open {
		if !ref.startedAs(start) {
			return factReduction{}, errors.New("runs: result publication differs from its open call")
		}
	} else {
		// Rejected calls can settle without a separate dispatch admission.
		var err error
		ref, reduced.events, err = r.toolStart(start)
		if err != nil {
			return factReduction{}, fmt.Errorf("%w: tool call start: %w", errExecutorContract, err)
		}
	}
	r.endToolAttempt(ref)
	events, err := r.completeTool(ref, result.Presentation)
	if err != nil {
		return factReduction{}, fmt.Errorf("%w: tool call end: %w", errExecutorContract, err)
	}
	r.tools.remove(ref.callID)
	reduced.events = append(reduced.events, events...)
	reduced.toolInvocations = []ToolInvocationCommit{{
		ToolAttempt: ref.attempt(r.cfg.Opened.ActiveSegmentID(), ToolInvocationCompleted),
		Publication: &result.Publication,
	}}
	if len(result.RoundResults) > 0 {
		reduced.conversationMessages = r.rootConversationMessages(corechat.NewToolMessage(result.RoundResults...))
	}
	return reduced, nil
}
