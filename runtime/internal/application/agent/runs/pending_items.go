package runs

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// An OpenRequest pairs a waiting Item with the review details kept in the
// continuation. A question needs only its Item.
type OpenRequest struct {
	Item     transcript.Item
	Approval *ApprovalPrompt
}

func (p Pending) requestItems(sessionID identity.SessionID, items map[identity.ItemID]transcript.Item) ([]transcript.Item, error) {
	members, err := p.validatedMembers()
	if err != nil {
		return nil, err
	}
	ordered := make([]transcript.Item, len(p.Interrupts))
	for i, open := range p.Interrupts {
		item, found := items[open.ItemID]
		if !found || item.ID() != open.ItemID || item.SessionID() != sessionID || item.RunID() != members[open.MemberID] {
			return nil, fmt.Errorf("interrupt item %q does not belong to run %q in session %q", open.ItemID, members[open.MemberID], sessionID)
		}
		ordered[i] = item
	}
	return ordered, nil
}

func (o OpenInterrupt) checkOpen(item transcript.Item) error {
	if o.Approval == nil {
		if item.Kind() != transcript.QuestionItem || item.Status() != transcript.ItemRunning {
			return errors.New("not a question awaiting answers")
		}
		return nil
	}
	call, ok := item.ToolCall()
	if !ok || item.Status() != transcript.ItemRunning || call.Approval != nil {
		return errors.New("not a tool call awaiting a verdict")
	}
	return nil
}

func (p Pending) openItems(sessionID identity.SessionID, items map[identity.ItemID]transcript.Item) ([]transcript.Item, error) {
	ordered, err := p.requestItems(sessionID, items)
	if err != nil {
		return nil, err
	}
	for i, item := range ordered {
		if err := p.Interrupts[i].checkOpen(item); err != nil {
			return nil, fmt.Errorf("interrupt item %q: %w", item.ID(), err)
		}
	}
	return ordered, nil
}

func (p Pending) openRequests(sessionID identity.SessionID, items map[identity.ItemID]transcript.Item) ([]OpenRequest, error) {
	ordered, err := p.openItems(sessionID, items)
	if err != nil {
		return nil, err
	}
	requests := make([]OpenRequest, len(ordered))
	for i, item := range ordered {
		requests[i].Item = item
		if a := p.Interrupts[i].Approval; a != nil {
			prompt, err := a.promptFor(item)
			if err != nil {
				return nil, err
			}
			requests[i].Approval = &prompt
		}
	}
	return requests, nil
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

func (p Pending) requestItemIDs() []identity.ItemID {
	ids := make([]identity.ItemID, 0, len(p.Interrupts))
	for _, open := range p.Interrupts {
		ids = append(ids, open.ItemID)
	}
	return ids
}

func (p Pending) ReadRequests(ctx context.Context, sessionID identity.SessionID, source ItemProjection) ([]OpenRequest, error) {
	items, err := source.Items(ctx, p.requestItemIDs())
	if err != nil {
		return nil, err
	}
	return p.openRequests(sessionID, indexItems(items))
}

// An accepted continuation can refer to already answered Items. Read the
// original set by ID, independently of the current open requests.
func (p Pending) readItems(ctx context.Context, source ItemProjection) (map[identity.ItemID]transcript.Item, error) {
	ids := p.requestItemIDs()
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

func (a ApprovalReview) promptFor(item transcript.Item) (ApprovalPrompt, error) {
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
