package runs

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (p Pending) ProjectInterrupts(itemsByID map[identity.ItemID]transcript.Item) ([]transcript.Interrupt, error) {
	members, err := p.validatedMembers()
	if err != nil {
		return nil, err
	}
	projected := make([]transcript.Interrupt, len(p.Interrupts))
	for index, open := range p.Interrupts {
		continuation := members[open.MemberID]
		item, found := itemsByID[open.ItemID]
		if !found || item.ID() != open.ItemID || item.RunID() != continuation.RunID {
			return nil, fmt.Errorf("interrupt item %q is not an item of run %q", open.ItemID, continuation.RunID)
		}
		value, err := open.project(item)
		if err != nil {
			return nil, fmt.Errorf("interrupt item %q: %w", open.ItemID, err)
		}
		projected[index] = value
	}
	return projected, nil
}

func (o OpenInterrupt) project(item transcript.Item) (transcript.Interrupt, error) {
	projected := transcript.Interrupt{
		ItemID: item.ID(), ItemOccurredAt: item.OccurredAt(),
		RunID: item.RunID(),
	}
	switch o.Type() {
	case run.InterruptApproval:
		call, present := item.ToolCall()
		if !present || item.Status() != transcript.ItemRunning || call.Approval != nil {
			return transcript.Interrupt{}, errors.New("is not a tool call awaiting a verdict")
		}
		projected.Prompt = transcript.Approval{
			Tool: call.Invocation, Cause: o.Approval.Cause,
		}
	case run.InterruptQuestion:
		question, present := item.Question()
		if !present || item.Status() != transcript.ItemRunning {
			return transcript.Interrupt{}, errors.New("is not a question awaiting answers")
		}
		projected.Prompt = question
	}
	return projected, nil
}

func drainedToolItem(
	itemsByID map[identity.ItemID]transcript.Item,
	runID identity.RunID,
	drained DrainedTool,
) (transcript.Item, error) {
	item, found := itemsByID[drained.ItemID]
	if !found || item.RunID() != runID || item.Kind() != transcript.ToolCall || item.Status() != transcript.ItemRunning {
		return transcript.Item{}, fmt.Errorf("drained tool item %q is not an open tool call of run %q", drained.ItemID, runID)
	}
	return item, nil
}

// An accepted continuation can refer to already answered Items. Read the
// original set by ID, independently of the current open requests.
func (p Pending) readItems(ctx context.Context, source ItemProjection) (map[identity.ItemID]transcript.Item, error) {
	ids := make([]identity.ItemID, 0, len(p.Interrupts))
	for _, open := range p.Interrupts {
		ids = append(ids, open.ItemID)
	}
	for _, continuation := range p.Continuations {
		for _, drained := range continuation.DrainedTools {
			ids = append(ids, drained.ItemID)
		}
	}
	items, err := source.Items(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("runs: read waiting items: %w", err)
	}
	if len(items) != len(ids) {
		return nil, fmt.Errorf("runs: found %d of %d waiting items", len(items), len(ids))
	}
	return indexItems(items), nil
}

func indexItems(items []transcript.Item) map[identity.ItemID]transcript.Item {
	index := make(map[identity.ItemID]transcript.Item, len(items))
	for _, item := range items {
		index[item.ID()] = item
	}
	return index
}

func (a ApprovalReview) Prompt(item transcript.Item) (ApprovalPrompt, error) {
	call, ok := item.ToolCall()
	if !ok {
		return ApprovalPrompt{}, errors.New("runs: approval item carries no tool call")
	}
	invocation := call.Invocation
	if _, rejected := invocation.Input.Rejected(); rejected {
		return ApprovalPrompt{}, errors.New("runs: rejected tool input cannot be approved")
	}
	value := ApprovalPrompt{
		CallID: a.ToolCallID, Tool: invocation.Tool, Name: invocation.Name, Title: invocation.Title,
		InputSchema: a.InputSchema, Arguments: invocation.Input.Arguments(), Cause: a.Cause,
	}
	return value, value.Validate()
}
