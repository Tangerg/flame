package bootstrap

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

const requestedSummary = "## Goal\nShip on Thursday."

// conversationModel answers every message and keeps what it was given to read.
type conversationModel struct {
	mu        sync.Mutex
	read      string
	summaries []string
	hold      chan struct{}
}

func (m *conversationModel) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	var read strings.Builder
	for index := range request.Messages {
		read.WriteString(request.Messages[index].Text())
		read.WriteByte('\n')
	}
	m.mu.Lock()
	hold := m.hold
	if !isCompactionRequest(request) {
		m.read = read.String()
		m.mu.Unlock()
		return completedTextResponse("Noted."), nil
	}
	m.summaries, m.hold = append(m.summaries, read.String()), nil
	m.mu.Unlock()
	if hold != nil {
		close(hold)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return completedTextResponse(requestedSummary), nil
}

// holdSummary lets the next summary wait for its stop and announces it.
func (m *conversationModel) holdSummary() <-chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hold = make(chan struct{})
	return m.hold
}

type conversation struct {
	*poMCPRuntime
	model     *conversationModel
	sessionID string
}

func openConversation(t *testing.T, model *conversationModel, providers scriptedProviders) (*conversation, *assemblyConfig) {
	t.Helper()
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = providers
	r := poMCPOpen(t, cfg)
	activateContinuityCompaction(t, r.Instance)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath),
	}}, fixtureCommandKey("open")).(*protocol.SessionInfo)
	return &conversation{poMCPRuntime: r, model: model, sessionID: session.ID}, &cfg
}

// say returns its Run and the conversation the model read to answer it.
func (c *conversation) say(text string) (runID, read string) {
	c.t.Helper()
	runID = c.runText(c.sessionID, text, fixtureCommandKey(text))
	c.model.mu.Lock()
	defer c.model.mu.Unlock()
	return runID, c.model.read
}

func (c *conversation) compaction(direction string) protocol.CompactSessionRequest {
	c.t.Helper()
	info := c.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: c.sessionID}, "").(*protocol.SessionInfo)
	return protocol.CompactSessionRequest{SessionKey: info.Key(), Condition: info.Current.Start.Condition, Direction: direction}
}

func (c *conversation) startCompaction(request protocol.CompactSessionRequest, label string) (*protocol.CompactionStarted, *sessionObservation) {
	c.t.Helper()
	watch := observeBefore(c.t, c.t.Context(), c.api, c.sessionID)
	started := c.must(delivery.SessionsCompact, request, fixtureCommandKey(label)).(*protocol.CompactionStarted)
	watch.rootID = started.RunID
	return started, watch
}

func (c *conversation) requireRead(read string, shown, hidden string) {
	c.t.Helper()
	if !strings.Contains(read, shown) || strings.Contains(read, hidden) {
		c.t.Fatalf("the model read %q, want %q and not %q", read, shown, hidden)
	}
}

func TestRequestedCompactionReplacesTheConversation(t *testing.T) {
	model := &conversationModel{}
	c, _ := openConversation(t, model, scriptedProviders{model: model})
	c.mustFail(delivery.SessionsCompact, c.compaction(""), fixtureCommandKey("nothing said"), protocol.ErrNothingToCompact)
	c.say("When do we ship?")
	last, _ := c.say("Who writes the notes?")

	request := c.compaction("Keep the release day.")
	started, watch := c.startCompaction(request, "compact")
	view := awaitBoundary(t, watch, "requested compaction")
	run := shownRun(view, started.RunID)
	if run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed || run.Compaction == nil || run.Compaction.Direction != request.Direction {
		t.Fatalf("compaction ended as %+v", run)
	}
	if summary, found := compactionSummary(view); !found || summary != requestedSummary {
		t.Fatalf("the Session shows the summary %q (found: %t)", summary, found)
	}
	if calls := c.api.modelCalls(t, request.SessionKey, started.RunID); len(calls) != 1 {
		t.Fatalf("recorded model calls of the summary = %+v", calls)
	}
	if replay := c.must(delivery.SessionsCompact, request, fixtureCommandKey("compact")).(*protocol.CompactionStarted); *replay != *started {
		t.Fatalf("the repeated command answered %+v, want %+v", replay, started)
	}
	c.mustFail(delivery.SessionsCompact, c.compaction(""), fixtureCommandKey("nothing new"), protocol.ErrNothingToCompact)
	if len(c.model.summaries) != 1 {
		t.Fatalf("the model wrote %d summaries", len(c.model.summaries))
	}
	for _, text := range []string{request.Direction, "When do we ship?", "Who writes the notes?"} {
		if !strings.Contains(c.model.summaries[0], text) {
			t.Fatalf("the summary was written without %q: %q", text, c.model.summaries[0])
		}
	}
	_, read := c.say("And the next release?")
	c.requireRead(read, requestedSummary, "When do we ship?")

	archive, err := c.api.exportArchive(t.Context(), c.sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restoreArchive(t.Context(), c.Endpoint(), *archive); err != nil {
		t.Fatal(err)
	}
	_, read = c.say("And after the restore?")
	c.requireRead(read, requestedSummary, "When do we ship?")
	restored := c.must(delivery.RunsGet, getRunRequest(t, c.api, started.RunID), "").(*protocol.RunDetail).Run
	if restored.Compaction == nil || *restored.Compaction != *run.Compaction {
		t.Fatalf("the restored Run lost its purpose: %+v", restored)
	}

	rollback := reviewRollback(t, c.Endpoint(), c.sessionID, last, protocol.RollbackHistory)
	if _, err := callSessionRollback(t.Context(), c.Endpoint(), rollback, fixtureCommandKey("undo")); err != nil {
		t.Fatal(err)
	}
	_, read = c.say("Without the summary?")
	c.requireRead(read, "When do we ship?", requestedSummary)
}

func TestUnfinishedRequestedCompactionKeepsTheConversation(t *testing.T) {
	model := &conversationModel{}
	c, cfg := openConversation(t, model, scriptedProviders{model: model})
	c.say("When do we ship?")
	outcome := func(runID string) runoutcome.Kind {
		t.Helper()
		run := c.must(delivery.RunsGet, getRunRequest(t, c.api, runID), "").(*protocol.RunDetail).Run
		if run.Outcome == nil {
			t.Fatalf("the Run has no outcome: %+v", run)
		}
		return run.Outcome.Kind
	}

	summarizing := c.model.holdSummary()
	request := c.compaction("")
	stopped, watch := c.startCompaction(request, "stopped")
	waitForSignal(t, summarizing, "the summary to stop")
	c.mustFail(delivery.RunsStart, protocol.StartRunRequest{
		Target: protocol.StartTarget{Kind: protocol.StartExisting, SessionID: c.sessionID, HistoryID: request.HistoryID, Condition: request.Condition},
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: "Meanwhile?"}},
	}, fixtureCommandKey("meanwhile"), protocol.ErrSessionBusy)
	working := c.must(delivery.RunsGet, getRunRequest(t, c.api, stopped.RunID), "").(*protocol.RunDetail).Run
	if steer := working.Actions.Steer; steer.Allowed() || steer.Reason != protocol.ErrSessionBusy.Error() {
		t.Fatalf("a running compaction takes messages: %+v", steer)
	}
	if _, err := stopRun(t.Context(), c.Instance, cancelRequest(t, c.api, stopped.RunID, "stop"), stopKey(fixtureCommandKey("stop"))); err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, watch, "stopped compaction")
	if kind := outcome(stopped.RunID); kind != runoutcome.Canceled {
		t.Fatalf("the stopped compaction ended as %s", kind)
	}
	_, read := c.say("Who writes the notes?")
	c.requireRead(read, "When do we ship?", requestedSummary)

	summarizing = c.model.holdSummary()
	interrupted, _ := c.startCompaction(c.compaction(""), "interrupted")
	waitForSignal(t, summarizing, "the summary to interrupt")
	c.poMCPRuntime = reopenPluginRuntime(t, c.poMCPRuntime, cfg)
	if kind := outcome(interrupted.RunID); kind != runoutcome.Canceled {
		t.Fatalf("the compaction that Runtime left behind ended as %s", kind)
	}
	_, read = c.say("And the next release?")
	c.requireRead(read, "When do we ship?", requestedSummary)

	activateHookProvider(t, c.api)
	writeHookSource(t, cfg.userHome, `{"hooks":[{"event":"PreCompact","command":"printf '%s' '{\"decision\":\"deny\",\"reason\":\"keep every word\"}'"}]}`)
	refused := c.invoke(delivery.SessionsCompact, c.compaction(""), fixtureCommandKey("refused"))
	if !errors.Is(refused.Failure, protocol.ErrForbidden) || !strings.Contains(refused.Failure.Error(), "keep every word") {
		t.Fatalf("a hook refused the compaction: %v", refused.Failure)
	}
	if count := len(c.model.summaries); count != 2 {
		t.Fatalf("the model was asked for %d summaries, want only the two that were interrupted", count)
	}
}
