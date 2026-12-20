package runs

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

type resumeBinding struct {
	callItems map[string]transcript.Item
	order     []DrainedTool
}

func resumeBindingFrom(continuation *treeContinuation, member Continuation) (resumeBinding, error) {
	var binding resumeBinding
	for _, answer := range continuation.answered {
		if answer.Approval == nil || answer.MemberID != member.MemberID {
			continue
		}
		item := continuation.items[answer.ItemID]
		call, ok := item.ToolCall()
		if !ok || call.Approval == nil {
			return resumeBinding{}, fmt.Errorf("resume Tool approval %q has no accepted resolution", item.ID())
		}
		binding.order = append(binding.order, DrainedTool{ItemID: item.ID(), CallID: answer.Approval.ToolCallID})
	}
	binding.order = append(binding.order, member.DrainedTools...)
	if len(binding.order) == 0 {
		return binding, nil
	}
	binding.callItems = make(map[string]transcript.Item, len(binding.order))
	for _, ref := range binding.order {
		item, err := drainedToolItem(continuation.items, member.RunID, ref)
		if err != nil {
			return resumeBinding{}, err
		}
		if _, claimed := binding.callItems[ref.CallID]; claimed {
			return resumeBinding{}, fmt.Errorf("resume Tool call %q already claimed", ref.CallID)
		}
		binding.callItems[ref.CallID] = item
	}
	return binding, nil
}

func (r *reducer) reuseOrCreateToolItem(callID string, invocation transcript.ToolInvocation, safetyClass tool.SafetyClass) (transcript.Item, bool, error) {
	if item, ok := r.resume.callItems[callID]; ok {
		original, _ := item.ToolCall()
		if !original.Invocation.MatchesSource(invocation.Name, invocation.Source, invocation.SourceFingerprint) {
			return transcript.Item{}, false, fmt.Errorf("resumed Tool call %q changes its identity", callID)
		}
		delete(r.resume.callItems, callID)
		return item, true, nil
	}
	id, err := r.nextItemID()
	if err != nil {
		return transcript.Item{}, false, err
	}
	item, err := transcript.NewToolCall(r.itemIdentity(id, r.now()), invocation, safetyClass)
	return item, false, err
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
