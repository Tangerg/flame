package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
)

// A reply that Memory cannot use loses no fact: the next compacted Run proposes
// them together, and what a person wrote stays as it is.
func TestMemoryKeepsLearnedFactsUntilTheyCanBeProposed(t *testing.T) {
	const windowed, window = "claude-memory-test", 14_000
	script := &memoryLearningScript{
		facts:    []string{"Run the linter before every commit.", "Release from the main branch."},
		curating: make(chan struct{}), resume: make(chan struct{}),
	}
	resume := sync.OnceFunc(func() { close(script.resume) })
	defer resume()
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = scriptedProviders{model: chat.ModelFunc(script.Call), facts: &catalog.Model{
		ID: windowed, ToolCall: true, Limits: catalog.Limits{MaxInputTokens: window},
		Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
	}}
	cfg.approvalMode = approval.ModeYolo
	if err := os.WriteFile(filepath.Join(cfg.defaultWorkspacePath, "fixture.txt"), []byte("read-only fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, cfg)
	r.startWorkers()
	activateContinuityCompaction(t, r.Instance)
	memory := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	r.awaitTool(memory.ID, "memory_search")
	authored := mustMemoryAdd(r, memoryAddRequest(r, memory.ID, testsupport.MemoryAddV3Input{
		Scope: testsupport.MemoryAddV3InputScopeProject, Cwd: cfg.defaultWorkspacePath, Content: "Deploy only after the review.",
	}), fixtureCommandKey("authored-fact"))
	proposed := watchPluginData(r, memory.source("memory-operations"))

	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Learn from compacted Runs"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	options := &protocol.RunOptions{Model: &protocol.SessionModel{Provider: cfg.defaultSelection.Provider(), Model: windowed}}
	run := func() {
		t.Helper()
		started, events, err := r.api.startObserved(t.Context(), session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Check the workspace."}}, options)
		if err != nil {
			t.Fatal(err)
		}
		if summary, compacted := compactionSummary(awaitBoundary(t, events, "a compacted Run")); !compacted || summary != longContextCompactionSummary {
			t.Fatalf("compaction summary = %q, found = %t", summary, compacted)
		}
		if finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, started.RunID), "").(*protocol.RunDetail).Run; finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("Run did not complete: %+v", finished)
		}
	}
	for range script.facts {
		run()
	}
	proposed()
	learned := map[string]*testsupport.MemoryListV3OutputItem{}
	query := testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeProject, Cwd: cfg.defaultWorkspacePath}
	rows := readMemoryPage(r, memory.ID, query).Rows
	for _, row := range rows {
		if row.Id == testsupport.MemoryListV3OutputItemID(authored.Id) {
			if generatedJSON(t, row) != generatedJSON(t, authored) {
				t.Fatalf("learning changed what a person wrote: %+v", row)
			}
			continue
		}
		if row.Status != testsupport.MemoryListV3OutputItemStatusPending || row.Origin != testsupport.MemoryListV3OutputItemOriginAuto {
			t.Fatalf("a learned fact skipped the review: %+v", row)
		}
		learned[row.Content] = row
	}
	first, second := learned[script.facts[0]], learned[script.facts[1]]
	if len(rows) != 3 || first == nil || second == nil {
		t.Fatalf("Memory proposed %+v", rows)
	}

	run()
	waitForSignal(t, script.curating, "curation of both pending facts")
	edit := memoryRequest(r, memory.ID, testsupport.MemoryUpdateV3Method, testsupport.MemoryUpdateV3Input{
		Id: testsupport.MemoryUpdateV3InputItemID(first.Id), ExpectedRevision: first.Revision, Content: new("Run the formatter before every commit."),
	})
	edited := pluginOutput[testsupport.MemoryUpdateV3Output](r, edit, fixtureCommandKey("correct-fact"))
	remove := memoryRequest(r, memory.ID, testsupport.MemoryDeleteV3Method, testsupport.MemoryDeleteV3Input{
		Id: testsupport.MemoryDeleteV3InputItemID(second.Id), ExpectedRevision: second.Revision,
	})
	pluginOutput[testsupport.MemoryDeleteV3Output](r, remove, fixtureCommandKey("forget-fact"))
	published := watchPluginData(r, memory.source("memory-operations"))
	resume()
	published()

	rows = readMemoryPage(r, memory.ID, query).Rows
	got := map[string]*testsupport.MemoryListV3OutputItem{}
	for _, row := range rows {
		got[row.Content] = row
	}
	fresh := got["Tag releases."]
	if len(rows) != 3 || fresh == nil || fresh.Status != testsupport.MemoryListV3OutputItemStatusPending || fresh.Origin != testsupport.MemoryListV3OutputItemOriginAuto ||
		generatedJSON(t, got[authored.Content]) != generatedJSON(t, authored) || generatedJSON(t, got[edited.Content]) != generatedJSON(t, edited) {
		t.Fatalf("curation after a correction and deletion = %s", generatedJSON(t, rows))
	}
}

// memoryLearningScript fills the context in every Run. Its first curation reply is
// malformed. Its third echoes both facts after a person has changed them.
// Conversations and Memory each call it one request at a time.
type memoryLearningScript struct {
	facts                []string
	curating, resume     chan struct{}
	conversation         int
	extracted, curations int
}

func (s *memoryLearningScript) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) != 0 {
		s.conversation++
		if s.conversation%2 == 1 {
			return maintenanceReadBatch(strings.Repeat(modelContextPressurePayload, 2)), nil
		}
		return completedTextResponse("The workspace is ready."), nil
	}
	switch prompt := request.Messages[0].Text(); {
	case strings.HasPrefix(prompt, "Summarize the earlier part of an agent conversation"):
		return completedTextResponse(longContextCompactionSummary), nil
	case strings.HasPrefix(prompt, "Extract durable facts from a coding-agent conversation"):
		s.extracted++
		if s.extracted == len(s.facts)+1 {
			return completedTextResponse(`["Tag releases.", "Test.", "Build.", "Check.", "Review.", "Format.", "Publish.", "Verify."]`), nil
		}
		if s.extracted > len(s.facts) {
			return nil, errors.New("Memory learned from a Run without compaction")
		}
		return completedTextResponse(fmt.Sprintf("[%q]", s.facts[s.extracted-1])), nil
	case strings.HasPrefix(prompt, "Curate a coding agent's project memory"):
		s.curations++
		if s.curations == 1 {
			return completedTextResponse("These facts look useful."), nil
		}
		for _, fact := range s.facts {
			if !strings.Contains(request.Messages[1].Text(), fact) {
				return nil, fmt.Errorf("curation lost %q", fact)
			}
		}
		if s.curations == 3 {
			close(s.curating)
			select {
			case <-s.resume:
				return completedTextResponse(fmt.Sprintf(`[%q, %q, "Tag releases."]`, s.facts[0], s.facts[1])), nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return completedTextResponse(fmt.Sprintf("[%q, %q]", s.facts[0], s.facts[1])), nil
	default:
		return nil, fmt.Errorf("unexpected request %q", prompt)
	}
}
