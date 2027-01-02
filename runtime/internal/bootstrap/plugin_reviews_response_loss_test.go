package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
)

func TestReviewToolRecoversCommittedReplyBeforeContinuingAfterResponseLoss(t *testing.T) {
	source := reviewExamplePackage(t)
	evidencePath := probeBackend(t, source, messageFault{method: "call", tool: "reviews_update_review", mode: "response"})
	var modelCalls atomic.Int32
	var observed atomic.Value
	model := reviewUpdateModel(&modelCalls, &observed)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = scriptedProviders{model: model}
	runtime := poMCPOpen(t, cfg)
	installed := poMCPActivate(runtime, source)
	runtime.awaitTools(installed.ID, toolCount(3))
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Lost review response"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	runID := runtime.runText(session.ID, "Resolve the inspected review", fixtureCommandKey("start"))
	request := runtime.reviewApproval(runID)
	accepted := runtime.respond(request, fixtureCommandKey("approved"))
	finished := runtime.must(delivery.RunsGet, getRunRequest(t, runtime.api, runID), "").(*protocol.RunDetail).Run
	if finished.Status != protocol.RunStatusFinished || finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("committed review was not recovered: %+v", finished)
	}
	items := runtime.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: getRunRequest(runtime.t, runtime.api, runID).SessionKey, RunID: runID, Order: protocol.ItemOrderAsc}, "").(*protocol.ItemPage)
	var updateCalls int
	for _, item := range items.Data {
		if item.Body.Tool != nil && item.Body.Tool.Name == "reviews_update_review" {
			updateCalls++
			if item.Body.Structured == nil || item.State != protocol.ItemSettled {
				t.Fatalf("recovered result missing from Tool history: %+v", item)
			}
		}
	}
	if updateCalls != 1 || modelCalls.Load() != 3 {
		t.Fatalf("review recovery duplicated or lost work: update calls=%d, model calls=%d", updateCalls, modelCalls.Load())
	}
	replayed := runtime.invoke(delivery.RunsRespond, request, fixtureCommandKey("approved"))
	if replayed.Failure != nil || replayed.Events != nil || !reflect.DeepEqual(accepted, replayed.Value) || modelCalls.Load() != 3 {
		t.Fatal("command replay replaced the recovered execution")
	}
	runtime.close()
	if err := cfg.stores.Close(); err != nil {
		t.Fatal(err)
	}

	encoded, err := os.ReadFile(evidencePath)
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		DataDirectory string `json:"dataDirectory"`
		Request       struct {
			Params struct {
				CommandID  string               `json:"commandID"`
				Invocation framecall.Invocation `json:"invocation"`
			} `json:"params"`
		} `json:"request"`
		Response struct {
			Result pluginsdk.ToolResult `json:"result"`
		} `json:"response"`
	}
	if err := json.Unmarshal(encoded, &evidence); err != nil {
		t.Fatal(err)
	}
	invocation := evidence.Request.Params.Invocation
	if invocation.Origin != extension.Model || invocation.Parent == "" || invocation.Target.Scope != extension.ScopeInstallation {
		t.Fatalf("calling-owner evidence was lost: %+v", invocation)
	}
	if invocation.ID == "" || invocation.ID == "provider-reused" || evidence.Request.Params.CommandID == "" || evidence.Response.Result.FailureKind != "" {
		t.Fatalf("probe did not witness the canonical committed invocation: %s", encoded)
	}
	if committed, ok := evidence.Response.Result.Output.Text(); !ok || observed.Load() != committed {
		t.Fatalf("model saw %v, want the original withheld result %q", observed.Load(), committed)
	}
	dataRoot, err := filepath.EvalSymlinks(cfg.stores.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	backendData, err := filepath.EvalSymlinks(evidence.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(dataRoot, backendData)
	if err != nil || !filepath.IsLocal(relative) || relative == "." {
		t.Fatal("backend data escaped the isolated Runtime")
	}
	cfg.stores = openTestStores(t, cfg.stores.DataDirectory)
	runtime = poMCPOpen(t, cfg)
	restored := runtime.must(delivery.RunsGet, getRunRequest(t, runtime.api, runID), "").(*protocol.RunDetail).Run
	if !reflect.DeepEqual(restored.Outcome, finished.Outcome) || modelCalls.Load() != 3 {
		t.Fatalf("restart changed the recovered outcome: %+v", restored)
	}
	if current := readReview(runtime, installed); current.Revision != 2 || current.Status != "resolved" {
		t.Fatalf("the lost update did not commit exactly once: %+v", current)
	}
}

func reviewUpdateModel(modelCalls *atomic.Int32, observed *atomic.Value) chat.Model {
	return chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("review"), nil
		}
		modelCalls.Add(1)
		conversation := withoutDeferredCatalog(request)
		for _, part := range conversation[len(conversation)-1].Parts {
			if result := part.ToolResult; result != nil && result.Name == "reviews_update_review" {
				text, ok := result.Output.Text()
				if result.IsError || !ok {
					return nil, errors.New("expected the committed review result")
				}
				observed.Store(text)
				return completedTextResponse("review updated"), nil
			}
		}
		call := loadToolsCall("provider-reused", "reviews_update_review")
		for _, definition := range request.Tools {
			if definition.Name == "reviews_update_review" {
				call.Name, call.Arguments = definition.Name, `{"id":"example-review","expected_revision":1,"status":"resolved"}`
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})
}

const reviewCrashRun = "FLAME_TEST_REVIEW_CRASH_RUN"
const reviewCrashRunner = "FLAME_TEST_REVIEW_CRASH_RUNNER"

func TestReviewSettlementCrashHelper(t *testing.T) {
	runID := os.Getenv(reviewCrashRun)
	if runID == "" {
		return
	}
	registerAcceptedTreeCrash(t)
	home := os.Getenv("FLAME_HOME")
	runtime := poMCPOpen(t, testRuntimeConfigAt(t, home, os.Getenv(reviewCrashRunner)))
	request := runtime.reviewApproval(runID)
	installAcceptedTreeCrashTrigger(t, home, crashAtToolSettlement.treePredicate())
	runtime.respond(request, fixtureCommandKey("approved"))
	t.Fatal("review tool settlement did not reach the crash point")
}

// The backend owns the result before Scope can record its settlement.
// Reopening must deliver the original result without running the update again.
func TestReviewToolRestoresItsCommittedResultAfterCrash(t *testing.T) {
	t.Run("available", func(t *testing.T) { testReviewToolRecovery(t, false) })
	t.Run("busy_tree", func(t *testing.T) { testReviewToolRecovery(t, true) })
}

func testReviewToolRecovery(t *testing.T, busy bool) {
	home, runner := disttest.TempDirectory(t), disttest.TempDirectory(t)
	cfg := testRuntimeConfigAt(t, home, runner)
	var modelCalls atomic.Int32
	var observed atomic.Value
	cfg.modelProviders = scriptedProviders{model: reviewUpdateModel(&modelCalls, &observed)}
	runtime := poMCPOpen(t, cfg)
	installed := poMCPActivate(runtime, reviewExamplePackage(t))
	runtime.awaitTools(installed.ID, toolCount(3))
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Review recovery"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	runID := runtime.runText(session.ID, "Resolve the inspected review", fixtureCommandKey("start"))
	request := runtime.reviewApproval(runID)
	runtime.close()
	if err := cfg.stores.Close(); err != nil {
		t.Fatal(err)
	}

	requireCrash(t, "TestReviewSettlementCrashHelper", "FLAME_HOME="+home, reviewCrashRun+"="+runID, reviewCrashRunner+"="+runner)
	dropAcceptedTreeCrashTrigger(t, home)

	cfg.stores = openTestStores(t, home)
	if _, found, err := cfg.stores.AcceptedContinuations.Find(t.Context(), testsupport.MustRunID(runID)); err != nil || found {
		t.Fatalf("tool dispatch still belongs to the approval: found=%t err=%v", found, err)
	}
	host, framework := assembleTestRuntimeWithFramework(t, cfg)
	runtime = &poMCPRuntime{t: t, Instance: host, framework: framework}
	t.Cleanup(runtime.close)
	var release func()
	if busy {
		var ok bool
		var err error
		release, ok, err = host.application.admissions.AcquireWorkingTreeMutation(cfg.defaultWorkspacePath)
		if err != nil || !ok {
			t.Fatalf("reserve review checkout: %t, %v", ok, err)
		}
		defer release()
	}
	runtime.api = startTestRuntime(t, host)
	runtime.startWorkers()
	if busy {
		blocked, err := runtime.api.query[*protocol.RunDetail](t.Context(), delivery.RunsGet, getRunRequest(t, runtime.api, runID))
		if err != nil {
			t.Fatal(err)
		}
		if !blocked.Run.Recovering || blocked.Run.Outcome != nil || observed.Load() != nil {
			t.Fatalf("while the workspace is busy: recovering=%t outcome=%+v result=%v", blocked.Run.Recovering, blocked.Run.Outcome, observed.Load())
		}
		release()
	}
	finished := waitForProtocolRunTerminal(t, t.Context(), runtime.api, runID).Run
	if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed || observed.Load() == nil || modelCalls.Load() != 3 {
		t.Fatalf("recovered review outcome=%+v calls=%d result=%v", finished.Outcome, modelCalls.Load(), observed.Load())
	}
	replay := runtime.invoke(delivery.RunsRespond, request, fixtureCommandKey("approved"))
	if replay.Failure != nil || replay.Events != nil || modelCalls.Load() != 3 {
		t.Fatalf("original answer was not replayed: %+v", replay)
	}
	if current := readReview(runtime, installed); current.Revision != 2 || current.Status != "resolved" {
		t.Fatalf("review update after recovery = %+v", current)
	}
}
