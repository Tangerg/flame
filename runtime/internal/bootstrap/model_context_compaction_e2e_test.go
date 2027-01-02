package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/builtin"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/models/catalog"
)

const modelCallsBeforeMidRunCompaction = 12

const replayEvidence = "first exchange <research & estimates>"

const longContextCompactionSummary = "## Goal\nKeep the long Run stable.\n\n## Progress\nTool rounds completed."

func TestRuntimeCompactsDuringOneLongRunBeforeTheNextMainModelCall(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	model := &longContextModel{expectedInstructions: "## Decisions and constraints"}
	const limit = modelCallsBeforeMidRunCompaction + 2 // one summary and the final reply
	host, api, stores := openLongContextRuntime(t, chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		main, summaries, _, _ := model.Snapshot()
		if isCompactionRequest(request) || main+summaries >= limit {
			checkCallBudget(t, request, 0, 0)
		} else {
			checkCallBudget(t, request, limit-main-summaries, limit)
		}
		return model.Call(ctx, request)
	}))
	ctx := t.Context()
	activateContinuityCompaction(t, host)
	activateDeferredSkillTool(t, host)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "mid-run compaction",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, sequence, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{
		Kind: protocol.InputText,
		Text: "Exercise one long Tool loop without ending the Run.",
	}}, &protocol.RunOptions{RunSettings: protocol.RunSettings{MaxModelCalls: new(int64(limit))}})
	if err != nil {
		t.Fatal(err)
	}
	events := awaitBoundary(t, sequence, "long compacting Run")
	finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Run.Status != protocol.RunStatusFinished || finished.Run.Outcome == nil ||
		finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run = %+v, want completed", finished)
	}
	if summary, found := compactionSummary(events); !found || summary != longContextCompactionSummary {
		t.Fatalf("Run compaction summary = %q/%t, want %q", summary, found, longContextCompactionSummary)
	}
	second, secondSequence, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{
		Kind: protocol.InputText,
		Text: "Continue from the compacted history in a fresh Run.",
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, secondSequence, "post-compaction fresh Run")
	secondFinished, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, second.RunID))
	if err != nil {
		t.Fatal(err)
	}
	if secondFinished.Run.Status != protocol.RunStatusFinished || secondFinished.Run.Outcome == nil ||
		secondFinished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("fresh Run after compaction = %+v, want completed", secondFinished)
	}
	mainCalls, summaryCalls, compactedMainCalls, summaryAtMainCalls := model.Snapshot()
	if mainCalls != modelCallsBeforeMidRunCompaction+2 || summaryCalls != 1 || compactedMainCalls != 2 {
		t.Fatalf(
			"model calls = main:%d summary:%d with_compacted_context:%d",
			mainCalls,
			summaryCalls,
			compactedMainCalls,
		)
	}
	if len(summaryAtMainCalls) != 1 || summaryAtMainCalls[0] < 2 ||
		summaryAtMainCalls[0] > modelCallsBeforeMidRunCompaction {
		t.Fatalf(
			"summary call boundaries = %v, want exactly once during main calls [2,%d]",
			summaryAtMainCalls,
			modelCallsBeforeMidRunCompaction,
		)
	}
	catalogs := model.Catalogs()
	for index, deferred := range catalogs {
		if deferred == "" || deferred != catalogs[0] {
			t.Fatalf("main call %d deferred catalog = %q, want the same frozen catalog before and after compaction", index+1, deferred)
		}
	}
	history, err := stores.Conversations.Read(ctx, testsupport.MustSessionID(session.ID))
	if err != nil {
		t.Fatal(err)
	}
	for index := range history {
		if strings.Contains(history[index].Text(), poDeferredCatalogMarker) {
			t.Fatalf("durable history message %d stores the per-request deferred catalog", index)
		}
	}
	if len(history) < 1+2*modelCallsBeforeMidRunCompaction ||
		history[0].Role != chat.RoleUser ||
		history[len(history)-1].Text() != "long Run completed after compaction" {
		t.Fatal("a summary replaced original messages in the session history")
	}
}

// A provider wants a message with reasoning back unchanged, so a summary would
// replace almost nothing here, and each further call would pay for another one.
func TestLongRunWritesNoSummaryThatMakesNoRoom(t *testing.T) {
	const rounds = 10
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	var calls, summaries atomic.Int32
	var tokens atomic.Int64
	host, api, _ := openLongContextRuntime(t, chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if isCompactionRequest(request) {
			summaries.Add(1)
			return completedTextResponse("Checked the goal."), nil
		}
		estimate, err := flamemodel.EstimateRequestTokens(request)
		if err != nil {
			return nil, err
		}
		tokens.Store(int64(estimate))
		round := calls.Add(1)
		if round > rounds {
			return completedTextResponse("Done."), nil
		}
		message := chat.NewAssistantMessage(
			chat.NewReasoningPart("Check the goal again.", []byte("signature")),
			chat.NewTextPart(modelContextPressurePayload),
			chat.NewToolCallPart(chat.ToolCall{ID: fmt.Sprintf("goal_%d", round), Name: string(builtin.GetGoal), Arguments: `{}`}),
		)
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	}))
	activateContinuityCompaction(t, host)
	session, err := api.command[*protocol.SessionInfo](t.Context(), "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "Thinking for long",
	}})
	if err != nil {
		t.Fatal(err)
	}
	runContextTurn(t, api, session.ID, "Check the goal ten times.")
	if tokens.Load() <= 80_000 {
		t.Fatalf("the last request took %d tokens, which calls for no summary", tokens.Load())
	}
	if count := summaries.Load(); count != 0 {
		t.Fatalf("the model wrote %d summaries that replaced nothing", count)
	}
}

func TestHistoryRestoresTheModelContextAtEachBoundary(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	const first = "Keep the cedar desk."
	const second = "Remove the brass lamp."
	const third = "Restore the green cabinet."
	const fourth = "Polish the walnut chair."
	const fifth = "Repair the oak floor."
	const sixth = "Install the glass door."
	const firstSummary = "Earlier furniture: " + first + " " + second
	const secondSummary = "Furniture decisions: " + first + " " + second + " " + third + " " + fourth

	// A discarded fact can survive inside a summary even after it vanishes
	// from the transcript. Observe the actual input to the next model call.
	model := chat.ModelFunc(func(_ context.Context, req *chat.Request) (*chat.Response, error) {
		has := func(text string) bool { return requestContainsText(req, text) }
		switch {
		case isCompactionRequest(req):
			if has(firstSummary) && has(fourth) {
				return completedTextResponse(secondSummary), nil
			}
			if has(first) && has(second) {
				return completedTextResponse(firstSummary), nil
			}
			return nil, errors.New("unexpected summary input")
		case has("Check the original decision"):
			if !has(first) || has(second) || has(third) || has(fourth) || has(fifth) || has(sixth) {
				return nil, errors.New("the first turn acquired a later decision")
			}
		case has("Check the first summary"):
			if !has(firstSummary) || !has(third) || !has(fourth) || has(fifth) || has(sixth) {
				return nil, errors.New("the retained summary or its suffix does not belong to this turn")
			}
		case has("Check the latest summary"):
			if !has(secondSummary) || !has(fifth) || !has(sixth) || has(firstSummary) {
				return nil, errors.New("the restored context did not use its latest summary")
			}
		}
		return completedTextResponse("Noted."), nil
	})
	host, api, _ := openLongContextRuntime(t, model)
	activateContinuityCompaction(t, host)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home), Title: "Restore earlier turns"}})
	if err != nil {
		t.Fatal(err)
	}
	turn := func(input string, size int) string {
		return runContextTurn(t, api, session.ID, input+strings.Repeat("界", size))
	}
	original := turn(first, 27_000)
	turn(second, 27_000)
	turn(third, 9_000)
	middle := turn(fourth, 24_000)
	turn(fifth, 21_000)
	turn(sixth, 29_000)

	archive, err := api.exportArchive(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	var summary *protocol.ArchiveCompaction
	for _, item := range archive.Items {
		if item.RunID == middle && item.Compaction != nil {
			summary = item.Compaction
			break
		}
	}
	if summary == nil {
		t.Fatal("archive lost the first summary")
	}
	// A plausible position in the archive can still be in this Run's future.
	covered := summary.CoveredMessages
	summary.CoveredMessages = 0
	for _, recorded := range archive.Runs {
		summary.CoveredMessages += len(recorded.Messages)
	}
	if _, err := previewArchive(ctx, host.Endpoint(), *archive, session.WorkspaceID); !errors.Is(err, protocol.ErrArchiveInvalid) {
		t.Fatalf("summary covering later turns: %v", err)
	}
	summary.CoveredMessages = covered
	if _, err := restoreArchive(ctx, host.Endpoint(), *archive); err != nil {
		t.Fatal(err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	host, api, _ = openLongContextRuntime(t, model)
	runContextTurn(t, api, session.ID, "Check the latest summary")

	review := reviewFork(t, host.Endpoint(), session.ID, original, "First decision", false)
	fork, err := api.command[*protocol.Forked](ctx, "history.fork", protocol.Confirmation{Preview: review.Preview})
	if err != nil {
		t.Fatal(err)
	}
	runContextTurn(t, api, fork.Session.ID, "Check the original decision")
	rollback := func(id, check string) {
		t.Helper()
		review := reviewRollback(t, host.Endpoint(), session.ID, id, protocol.RollbackHistory)
		if _, err := callSessionRollback(ctx, host.Endpoint(), review, fixtureCommandKey("rollback-"+id)); err != nil {
			t.Fatal(err)
		}
		runContextTurn(t, api, session.ID, check)
	}
	rollback(middle, "Check the first summary")
	rollback(original, "Check the original decision")
}

func TestReleasedShellDisappearsFromCompactedContext(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()
	const summary = "The build completed."
	launch := shellCall("printf built", true)
	launch.ID = "build"
	var last atomic.Pointer[chat.Request]
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if isCompactionRequest(request) {
			return completedTextResponse(summary), nil
		}
		last.Store(request)
		if requestContainsText(request, summary) {
			return completedTextResponse("Checked retained commands."), nil
		}
		if toolResultNamed(request, launch.Name) != nil {
			return completedTextResponse(strings.Repeat(modelContextPressurePayload, 10)), nil
		}
		return toolCallResponse(deferredToolCall(request, "find-shell", launch)), nil
	})
	host, api, stores := openLongContextRuntime(t, model)
	activateContinuityCompaction(t, host)
	if err := stores.ApprovalModes.SetDefaultMode(ctx, approval.ModeYolo); err != nil {
		t.Fatal(err)
	}
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "Build log",
	}})
	if err != nil {
		t.Fatal(err)
	}
	buildLog := func() protocol.Shell {
		t.Helper()
		page, err := api.query[*protocol.Page[protocol.Shell]](ctx, "shells.list", protocol.ListShellsRequest{SessionID: session.ID})
		if err != nil || len(page.Data) != 1 {
			t.Fatalf("retained build log = %+v, %v", page, err)
		}
		return page.Data[0]
	}
	marker := execution.RuntimeContextOpening(execution.RuntimeContextRetainedShells)
	runContextTurn(t, api, session.ID, "Build and give a detailed report.")
	first := last.Load()
	log := buildLog()
	if !requestContainsText(first, marker) {
		t.Fatal("the build request did not see its retained output")
	}
	key := protocol.ShellKey{SessionID: session.ID, ShellID: log.ID}
	stream := host.Endpoint().Invoke(ctx, "shells.watch", protocol.WatchShellRequest{ShellKey: key}, protocol.CommandOptions{})
	_, events, err := stream.Stream[*protocol.ShellStart, protocol.ShellEvent]("shells.watch")
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range events {
		if err != nil {
			t.Fatal(err)
		}
	}
	runContextTurn(t, api, session.ID, "Which build logs can I read?")
	compacted := last.Load()
	history, tail := splitRuntimeTail(compacted.Messages)
	if !messagesContainText(history, summary) || messagesContainText(history, marker) {
		t.Fatal("the compacted history must contain the summary without the live shell list")
	}
	if !messagesContainText(tail, marker) || !messagesContainText(tail, log.ID) || !messagesContainText(tail, log.Title) {
		t.Fatalf("the request tail lost the retained build log %q", log.ID)
	}
	if _, err := api.command[*protocol.Removed](ctx, "shells.release", protocol.ReleaseShellRequest{
		ShellKey: key, Version: buildLog().Version,
	}); err != nil {
		t.Fatal(err)
	}
	runContextTurn(t, api, session.ID, "Check the build logs again.")
	if requestContainsText(last.Load(), marker) {
		t.Fatalf("the request still advertises released output %q", log.ID)
	}
}

func TestRunUsesTheSelectedWindowBeforeAndAfterInputContributions(t *testing.T) {
	const window = 32_768
	var calls atomic.Int32
	var firstTokens atomic.Int64
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = scriptedProviders{
		model: chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
			tokens, err := flamemodel.EstimateRequestTokens(request)
			if err != nil {
				return nil, err
			}
			if calls.Add(1) == 1 {
				firstTokens.Store(int64(tokens))
			}
			return completedTextResponse("accepted"), nil
		}),
		facts: &catalog.Model{
			ID: cfg.defaultSelection.Model(), ToolCall: true, Limits: catalog.Limits{ContextWindow: window},
			Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
		},
	}
	r := poMCPOpen(t, cfg)
	session := func(key string) string {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{
			SessionDestination: protocol.SessionDestination{Title: "Final request budget"},
		}, fixtureCommandKey("session-"+key)).(*protocol.SessionInfo).ID
	}
	turn := func(sessionID, key, text string) *protocol.RunDetail {
		t.Helper()
		runID := r.runText(sessionID, text, fixtureCommandKey("start-"+key))
		return r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail)
	}
	expectRefusal := func(detail *protocol.RunDetail) {
		t.Helper()
		outcome := detail.Run.Outcome
		if outcome == nil || outcome.Kind != runoutcome.Failed || outcome.Problem == nil || outcome.Problem.Code != protocol.ProblemModelInputTooLarge {
			t.Fatalf("oversized input outcome = %s", generatedJSON(t, outcome))
		}
		if detail.LocalCallsUsed != 0 || detail.Run.Usage.Calls != 0 || calls.Load() != 1 {
			t.Fatalf("calls for refused input = %d, usage = %+v, total provider calls = %d", detail.LocalCallsUsed, detail.Run.Usage, calls.Load())
		}
	}
	// With no earlier turns to summarize, the opening can use the whole window.
	original := session("plain")
	accepted := turn(original, "protected", strings.Repeat("界", 22_000)).Run.Outcome
	if accepted == nil || accepted.Kind != runoutcome.Completed || firstTokens.Load() <= window*8/10 || firstTokens.Load() > window {
		t.Fatalf("opening used %d tokens in a %d token window, outcome = %+v", firstTokens.Load(), window, accepted)
	}
	// The new message alone cannot fit, even without the existing history.
	expectRefusal(turn(original, "oversized", strings.Repeat("界", 33_000)))

	// This contributor expands each X to a longer label without reserving output.
	contract := testsupport.Must(pluginsdk.ModelInputContract())
	contributor := installCallContributor(t, r, fixturePath("call-contributor"), "model-input", "X", contract)
	r.must(delivery.BindingsCompose, r.compose(contract.Config().Reference, contributor.source("contributor")), fixtureCommandKey("expand-input"))
	expectRefusal(turn(session("contributed"), "expanded", strings.Repeat("X", 8192)))
}

func TestCompactionFitsTheSelectedUtilityModel(t *testing.T) {
	ctx := t.Context()
	const characters = 70_001
	const combined = "The report covers both regions."
	const followUp = "Which regions did the report cover?"
	var seen atomic.Int64
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if isCompactionRequest(request) {
			input := request.Messages[len(request.Messages)-1].Text()
			if n := strings.Count(input, "界"); n > 0 {
				seen.Add(int64(n))
				switch {
				case strings.Contains(input, "north"):
					return completedTextResponse("Northern region"), nil
				case strings.Contains(input, "south"):
					return completedTextResponse("Southern region"), nil
				default:
					return completedTextResponse("Measurements"), nil
				}
			}
			if !strings.Contains(input, "Northern region") || !strings.Contains(input, "Southern region") {
				return nil, errors.New("lost a region while combining partial summaries")
			}
			return completedTextResponse(combined), nil
		}
		if requestContainsText(request, followUp) {
			if !requestContainsText(request, combined) {
				return nil, errors.New("the next Run did not receive the combined summary")
			}
			return completedTextResponse("Both regions."), nil
		}
		return completedTextResponse("north " + strings.Repeat("界", characters) + " south"), nil
	})
	cfg := testRuntimeConfig(t)
	cfg.utilityModel = testsupport.MustModelSelection("anthropic", "short-context")
	cfg.modelProviders = scriptedProviders{model: model, facts: &catalog.Model{
		ID: "short-context", Limits: catalog.Limits{ContextWindow: 32_768},
		Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
	}}
	host, api := buildProtocolRuntime(t, cfg)
	activateContinuityCompaction(t, host)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, cfg.defaultWorkspacePath), Title: "Regional report",
	}})
	if err != nil {
		t.Fatal(err)
	}
	runContextTurn(t, api, session.ID, "Report on the covered regions.")
	runContextTurn(t, api, session.ID, strings.Repeat("詳", 32_000)+"\n"+followUp)
	if got := seen.Load(); got != characters {
		t.Fatalf("the utility model received %d report characters, want %d", got, characters)
	}
}

func runContextTurn(t *testing.T, api *protocolFixture, sessionID, input string) string {
	t.Helper()
	started, changes, err := api.startObserved(t.Context(), sessionID, []protocol.InputBlock{{Kind: protocol.InputText, Text: input}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	info := awaitBoundary(t, changes, "context preparation").Info
	if info.LastRootID() != started.RunID || info.LastRoot == nil || info.LastRoot.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run %s: %s", started.RunID, generatedJSON(t, info.LastRoot))
	}
	return started.RunID
}

func TestSteeringDuringContextPreparationReachesTheFirstModelCall(t *testing.T) {
	const steer = "Use only the decisions in the newest summary."
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	preparing, release, observed := make(chan struct{}), make(chan struct{}), make(chan struct{}, 1)
	releasePreparation := sync.OnceFunc(func() { close(release) })
	defer releasePreparation()
	var firstPreparation sync.Once
	model := &longContextModel{}
	caller := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if isCompactionRequest(request) {
			firstPreparation.Do(func() { close(preparing) })
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		} else if requestContainsText(request, longContextCompactionSummary) {
			if !requestContainsText(request, steer) {
				return nil, errors.New("model dispatched a prepared context before applying the accepted steer")
			}
			observed <- struct{}{}
			return completedTextResponse("Applied the newest guidance."), nil
		}
		return model.Call(ctx, request)
	})
	host, api, _ := openLongContextRuntime(t, caller)
	activateContinuityCompaction(t, host)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home),
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, sequence, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Keep working until context preparation is needed."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	events := sequence
	select {
	case <-preparing:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("the Run did not begin context preparation")
	}
	run, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if !run.Run.Actions.Steer.Allowed() {
		t.Fatalf("active root cannot receive input: %+v", run)
	}
	request := protocol.SteerRunRequest{SessionKey: session.Key(), RootRunID: started.RunID, Condition: run.Run.Actions.Steer.Condition, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: steer}}}
	if failure := host.Endpoint().Invoke(ctx, delivery.RunsSteer, request, protocol.CommandOptions{IdempotencyKey: "steer-before-initial-call"}).Failure; failure != nil {
		t.Fatal(failure)
	}
	releasePreparation()
	awaitBoundary(t, events, "steering during context preparation")
	run, err = api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if run.Run.Outcome == nil {
		t.Fatal("the steered Run did not finish")
	}
	if run.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("the steered Run ended with %s: %q, error=%+v, loss=%+v", run.Run.Outcome.Kind, run.Run.Outcome.Detail, run.Run.Outcome.Problem, run.Run.Outcome.LossReason)
	}
	select {
	case <-observed:
	default:
		t.Fatal("the accepted steer did not reach the next model call")
	}
}

func activateContinuityCompaction(t *testing.T, host *Instance) {
	t.Helper()
	runtime := &poMCPRuntime{t: t, Instance: host}
	activateWorkflow(runtime, filepath.Join(firstPartyPackages, "trajectory"), "continuity-compaction", pluginsdk.CompactionReference, "continuity-compaction")
}

// This window triggers one compaction in the middle of the scripted tool rounds.
func openLongContextRuntime(t *testing.T, model chat.Model) (*Instance, *protocolFixture, *persistence.Bundle) {
	t.Helper()
	stores := openProtocolStores(t)
	providers := scriptedProviders{model: model, facts: &catalog.Model{
		ID: "claude-test", ToolCall: true, Limits: catalog.Limits{ContextWindow: 100_000},
		Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
	}}
	runner := testsupport.NewProcessRunner(t, testsupport.CurrentDistribution(t), disttest.TempDirectory(t))
	cfg := protocolHostConfig(t, stores, providers, runner)
	host, api := buildProtocolRuntime(t, cfg)
	return host, api, stores
}

type longContextModel struct {
	expectedInstructions string
	mu                   sync.Mutex
	mainCalls            int
	summaryCalls         int
	compactedMainCalls   int
	summaryAtMainCalls   []int
	catalogs             []string
}

func (l *longContextModel) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if isCompactionRequest(request) {
		if !requestContainsText(request, l.expectedInstructions) {
			return nil, fmt.Errorf("utility request did not use the selected compaction instructions %q", l.expectedInstructions)
		}
		for index := range request.Messages {
			if strings.Contains(request.Messages[index].Text(), poDeferredCatalogMarker) {
				return nil, errors.New("compaction input folded the per-request deferred catalog")
			}
		}
		transcript := request.Messages[len(request.Messages)-1].Text()
		for _, fact := range []string{"call_goal_01", string(builtin.GetGoal), "arguments={}", "error=false"} {
			if !strings.Contains(transcript, fact) {
				return nil, fmt.Errorf("compaction input lost tool execution fact %q", fact)
			}
		}
		l.summaryCalls++
		l.summaryAtMainCalls = append(l.summaryAtMainCalls, l.mainCalls)
		return completedTextResponse(longContextCompactionSummary), nil
	}
	l.mainCalls++
	deferred, err := deferredCatalogOf(request)
	if err != nil {
		return nil, err
	}
	l.catalogs = append(l.catalogs, deferred)
	if l.mainCalls <= modelCallsBeforeMidRunCompaction {
		if !hasToolDefinition(request.Tools, string(builtin.GetGoal)) {
			return nil, fmt.Errorf("main model request does not expose %s", builtin.GetGoal)
		}
		call := chat.ToolCall{
			ID: fmt.Sprintf("call_goal_%02d", l.mainCalls), Name: string(builtin.GetGoal), Arguments: `{}`,
		}
		message := chat.NewAssistantMessage(
			chat.NewTextPart(modelContextPressurePayload),
			chat.NewToolCallPart(call),
		)
		if l.mainCalls == 1 {
			if err := message.Metadata.Set("provider/replay", replayEvidence); err != nil {
				return nil, err
			}
		}
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	}
	sawSummary := false
	for index := range request.Messages {
		if strings.HasPrefix(request.Messages[index].Text(), "[Earlier conversation summary]") {
			sawSummary = true
			break
		}
	}
	if !sawSummary {
		return nil, fmt.Errorf("main call %d reached the provider without compacted context", l.mainCalls)
	}
	if err := chat.ValidateTranscript(request.Messages); err != nil {
		return nil, err
	}
	var retained int
	for _, message := range request.Messages {
		evidence, found, err := message.Metadata.Decode[string]("provider/replay")
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		calls := message.ToolCalls()
		if evidence != replayEvidence || message.Text() != modelContextPressurePayload || len(calls) != 1 || calls[0].ID != "call_goal_01" {
			return nil, errors.New("compaction changed the provider's original exchange")
		}
		retained++
	}
	if retained != 1 {
		return nil, fmt.Errorf("provider received %d copies of the original exchange after compaction", retained)
	}
	l.compactedMainCalls++
	return completedTextResponse("long Run completed after compaction"), nil
}

func (l *longContextModel) Snapshot() (
	mainCalls int,
	summaryCalls int,
	compactedMainCalls int,
	summaryAtMainCalls []int,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.mainCalls, l.summaryCalls, l.compactedMainCalls, append([]int(nil), l.summaryAtMainCalls...)
}

func (l *longContextModel) Catalogs() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.catalogs...)
}

func isCompactionRequest(request *chat.Request) bool {
	return request != nil && len(request.Messages) > 0 && len(request.Tools) == 0
}

func hasToolDefinition(definitions []toolcontract.Definition, name string) bool {
	for _, definition := range definitions {
		if definition.Name == name {
			return true
		}
	}
	return false
}

func completedTextResponse(text string) *chat.Response {
	message := chat.NewAssistantMessage(chat.NewTextPart(text))
	return &chat.Response{Message: &message, FinishReason: chat.FinishReasonStop}
}

func compactionSummary(change *protocol.SessionView) (string, bool) {
	for _, item := range change.Items.Data {
		if item.Kind == protocol.ItemCompaction {
			return item.Body.Summary, true
		}
	}
	return "", false
}
