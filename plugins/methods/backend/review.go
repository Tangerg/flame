package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/builtin"
	runtimeclient "github.com/Tangerg/flame/packages/go-sdk/client"
	"github.com/Tangerg/flame/packages/go-sdk/pagination"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/plugins/methods/internal/wire"
)

type reviewSlot string

const (
	reviewSlotA reviewSlot = "A"
	reviewSlotB reviewSlot = "B"

	reviewPassed = "passed"
	reviewFailed = "failed"
	passMarker   = "PASS"

	reviewEvidenceCharacters = 2048
	reviewTranscriptPageSize = 100
)

type reviewAssignment struct {
	Summary      string `json:"summary"`
	Instructions string `json:"instructions"`
	slot         reviewSlot
}

func methodAssignments(work record) []reviewAssignment {
	handoff := fmt.Sprintf("\n\nReview handoff %s on base %s. Keep the worktree read-only. Begin your final response with %s or FAIL, followed by the evidence.", work.Handoff, work.Base, passMarker)
	return []reviewAssignment{
		{slot: reviewSlotA, Summary: "Method review A", Instructions: work.Version.ReviewA + handoff},
		{slot: reviewSlotB, Summary: "Method review B", Instructions: work.Version.ReviewB + handoff},
	}
}

func (a reviewAssignment) matches(tool *protocol.ToolInvocation) bool {
	if tool == nil || tool.Name != string(builtin.DelegateTask) {
		return false
	}
	summary, _ := tool.Arguments["summary"].(string)
	instructions, _ := tool.Arguments["instructions"].(string)
	return summary == a.Summary && instructions == a.Instructions
}

func advanceReview(ctx context.Context, host *runtimeclient.Client, work *record) error {
	preview, err := currentWorktree(ctx, host, *work)
	if err != nil {
		return err
	}
	if preview.Digest != work.Handoff {
		return refuse("the worktree or handoff target changed during review")
	}
	if work.Review == nil {
		started, err := startMethodRun(ctx, host, *work, reviewStage)
		if err != nil {
			return err
		}
		work.Review, work.Reason = started, ""
		return nil
	}
	planned := methodAssignments(*work)
	observation, err := readReview(ctx, host, work.Review, planned)
	if err != nil {
		return err
	}
	checks := observation.checks
	work.Checks, work.Reason = checks, ""
	done, err := methodRunCompleted(&observation.parent)
	if err != nil || !done {
		return err
	}
	if len(checks) != len(planned) || slices.ContainsFunc(checks, func(check wire.Review) bool {
		return check.Status != reviewPassed
	}) {
		return refuse("both original reviewers must return passing evidence")
	}
	digest, err := methodDigest(struct {
		Execution, Version, Handoff string
		Checks                      []wire.Review
	}{work.ID, work.Version.ID, work.Handoff, checks})
	if err != nil {
		return err
	}
	work.Digest, work.State = digest, wire.Awaiting
	return nil
}

type reviewObservation struct {
	parent protocol.RunRef
	checks []wire.Review
}

func readReview(ctx context.Context, host *runtimeclient.Client, parent *wire.Run, planned []reviewAssignment) (reviewObservation, error) {
	options := protocol.CallOptions{RequestMeta: protocol.RequestMeta{ClientCapabilities: &protocol.ClientCapabilities{
		Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
	}}}
	// Separate reads could mistake a child's earlier progress for failed evidence.
	page, err := host.ListRuns(ctx, protocol.ListRunsRequest{
		SessionID: parent.SessionID, IncludeDescendants: true, PageQuery: protocol.PageQuery{Limit: new(len(planned) + 1)},
	}, options)
	if err != nil {
		return reviewObservation{}, err
	}
	if page.NextCursor != "" {
		return reviewObservation{}, refuse("the original review launched additional Runs")
	}
	index := slices.IndexFunc(page.Data, func(run protocol.RunRef) bool { return run.ID == parent.ID })
	if index < 0 {
		return reviewObservation{}, refuse("the original method Run is unavailable")
	}
	root := page.Data[index]
	if root.SessionID != parent.SessionID {
		return reviewObservation{}, protocol.ErrInvalidResponse
	}
	observation := reviewObservation{parent: root, checks: make([]wire.Review, 0, len(planned))}
	if len(page.Data) == 1 {
		return observation, nil
	}
	parentItems, err := runItems(ctx, host, parent.ID, options)
	if err != nil {
		return reviewObservation{}, err
	}
	results := make(map[reviewSlot]wire.Review, len(planned))
	for _, run := range page.Data {
		if run.ID == parent.ID {
			continue
		}
		if run.ParentRunID != parent.ID || run.SessionID != parent.SessionID {
			return reviewObservation{}, refuse("a review Run is outside the original parent")
		}
		slot, matched := reviewAssignmentSlot(parentItems, run.SpawnedByItemID, planned)
		if _, duplicate := results[slot]; duplicate || !matched {
			return reviewObservation{}, refuse("a review Run did not use an original distinct assignment")
		}
		evidence, err := readReviewEvidence(ctx, host, slot, run, options)
		if err != nil {
			return reviewObservation{}, err
		}
		results[slot] = evidence
	}
	for _, assigned := range planned {
		if result, known := results[assigned.slot]; known {
			observation.checks = append(observation.checks, result)
		}
	}
	return observation, nil
}

func reviewAssignmentSlot(items []protocol.Item, spawnedBy string, planned []reviewAssignment) (reviewSlot, bool) {
	item := slices.IndexFunc(items, func(item protocol.Item) bool { return item.ID == spawnedBy })
	if item < 0 {
		return "", false
	}
	for _, assigned := range planned {
		if assigned.matches(items[item].Tool) {
			return assigned.slot, true
		}
	}
	return "", false
}

func readReviewEvidence(ctx context.Context, host *runtimeclient.Client, slot reviewSlot, run protocol.RunRef, options protocol.CallOptions) (wire.Review, error) {
	evidence := wire.Review{Slot: string(slot), RunID: run.ID, Status: string(run.Status)}
	if run.Status != protocol.RunStatusFinished {
		return evidence, nil
	}
	evidence.Status = reviewFailed
	if run.Outcome == nil || run.Outcome.Type != runoutcome.Completed {
		return evidence, nil
	}
	items, err := runItems(ctx, host, run.ID, options)
	if err != nil {
		return wire.Review{}, err
	}
	evidence.Result = reviewAnswer(items)
	line, _, _ := strings.Cut(strings.TrimSpace(evidence.Result), "\n")
	if line == passMarker || strings.HasPrefix(line, passMarker+" ") || strings.HasPrefix(line, passMarker+":") {
		evidence.Status = reviewPassed
	}
	return evidence, nil
}

func reviewAnswer(items []protocol.Item) string {
	for _, item := range items {
		if item.Type != protocol.ItemTypeAgentMessage || item.Phase != protocol.MessagePhaseFinalAnswer ||
			item.Status != protocol.ItemStatusCompleted || item.Redacted {
			continue
		}
		var response strings.Builder
		for _, block := range item.Content {
			if block.Type == protocol.ContentBlockText {
				response.WriteString(block.Text)
			}
		}
		text := []rune(response.String())
		return string(text[:min(len(text), reviewEvidenceCharacters)])
	}
	return ""
}

func runItems(ctx context.Context, host *runtimeclient.Client, run string, options protocol.CallOptions) ([]protocol.Item, error) {
	var items []protocol.Item
	var pages pagination.Traversal
	for {
		page, err := host.ListItems(ctx, protocol.ListItemsRequest{
			Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: run},
			Order: protocol.ItemOrderDesc, PageQuery: protocol.PageQuery{Limit: new(reviewTranscriptPageSize), Cursor: pages.Cursor()},
		}, options)
		if err != nil {
			return nil, err
		}
		if err := pages.Advance(page.NextCursor); err != nil {
			return nil, fmt.Errorf("%w: review transcript: %w", protocol.ErrInvalidResponse, err)
		}
		items = append(items, page.Data...)
		if page.NextCursor == "" {
			return items, nil
		}
	}
}
