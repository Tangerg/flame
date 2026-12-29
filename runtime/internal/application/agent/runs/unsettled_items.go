package runs

import (
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type unsettledItems struct {
	requests []transcript.Item
	tools    []transcript.Item
}

func (p Pending) matchItems(open map[identity.ItemID]transcript.Item) (unsettledItems, error) {
	requests, err := p.ProjectInterrupts(open)
	if err != nil {
		return unsettledItems{}, err
	}
	matched := unsettledItems{requests: make([]transcript.Item, len(requests))}
	for i, request := range requests {
		matched.requests[i] = open[request.ItemID]
	}
	for _, member := range p.Continuations {
		for _, ref := range member.DrainedTools {
			item, err := drainedToolItem(open, member.RunID, ref)
			if err != nil {
				return unsettledItems{}, err
			}
			matched.tools = append(matched.tools, item)
		}
	}
	if n := len(requests) + len(matched.tools); n != len(open) {
		return unsettledItems{}, fmt.Errorf("pending set covers %d of %d open items", n, len(open))
	}
	return matched, nil
}

func (p unsettledItems) withdraw(by transcript.ResolutionOwner, at time.Time, failures map[identity.ItemID]tool.Failure) ([]transcript.Replacement, error) {
	items := make([]transcript.Replacement, 0, len(p.requests)+len(p.tools))
	for _, item := range p.requests {
		change, err := item.Withdraw(by, at)
		if err != nil {
			return nil, fmt.Errorf("runs: withdraw request %q: %w", item.ID(), err)
		}
		items = append(items, change)
	}
	for _, item := range p.tools {
		failure, started := failures[item.ID()]
		if !started {
			failure = tool.Failure{Kind: tool.FailureCanceled}
		}
		change, err := item.AbandonToolCall(failure, at)
		if err != nil {
			return nil, fmt.Errorf("runs: settle waiting item %q: %w", item.ID(), err)
		}
		items = append(items, change)
	}
	return items, nil
}
