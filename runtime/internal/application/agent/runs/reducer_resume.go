package runs

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

type resumeBinding struct {
	callItems map[string]transcript.Item
	order     []DrainedTool
}

// An answered approval precedes the attempts drained at the same pause.
func (e *executorRoutes) bindResumedTools(continuation *treeContinuation) error {
	for _, answer := range continuation.answered {
		if answer.Approval == nil {
			continue
		}
		item := continuation.items[answer.ItemID]
		call, ok := item.ToolCall()
		if !ok || call.Approval == nil {
			return fmt.Errorf("resume tool approval %q has no accepted resolution", answer.ItemID)
		}
		ref := DrainedTool{ItemID: answer.ItemID, CallID: answer.Approval.ToolCallID}
		if err := e.byMember[answer.MemberID].bindTool(continuation, ref); err != nil {
			return err
		}
	}
	for _, member := range continuation.continuations {
		route := e.byRunID[member.RunID]
		for _, ref := range member.DrainedTools {
			if err := route.bindTool(continuation, ref); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *executorRoute) bindTool(continuation *treeContinuation, ref DrainedTool) error {
	item, err := drainedToolItem(continuation.items, e.runID, ref)
	if err != nil {
		return err
	}
	binding := &e.reducer.resume
	if binding.callItems == nil {
		binding.callItems = make(map[string]transcript.Item)
	}
	if _, claimed := binding.callItems[ref.CallID]; claimed {
		return fmt.Errorf("resume tool call %q already claimed", ref.CallID)
	}
	binding.order = append(binding.order, ref)
	binding.callItems[ref.CallID] = item
	return nil
}

func (r *reducer) reuseOrCreateToolItem(callID string, invocation transcript.ToolInvocation) (transcript.Item, error) {
	if item, ok := r.resume.callItems[callID]; ok {
		original, _ := item.ToolCall()
		if !original.Invocation.SameTool(invocation) {
			return transcript.Item{}, fmt.Errorf("resumed tool call %q changes its identity", callID)
		}
		delete(r.resume.callItems, callID)
		return item, nil
	}
	return transcript.NewToolCall(r.itemIdentity(NewItemID()), invocation)
}

func (r *resumeBinding) remainingDrainedTools() []DrainedTool {
	if len(r.callItems) == 0 {
		return nil
	}
	out := make([]DrainedTool, 0, len(r.callItems))
	for _, tool := range r.order {
		if _, pending := r.callItems[tool.CallID]; pending {
			out = append(out, tool)
		}
	}
	return out
}
