package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	toolcontract "github.com/Tangerg/scope/core/tool"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	"github.com/Tangerg/scope/models/catalog"
)

const modelCallsBeforeMidRunCompaction = 12

const longContextCompactionSummary = "## Goal\nKeep the long Run stable.\n\n## Progress\nTool rounds completed."

func TestRuntimeCompactsDuringOneLongRunBeforeTheNextMainModelCall(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	model := &longContextModel{expectedInstructions: "## Decisions and constraints"}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := composeConfig(
		config.Settings{DefaultSelection: testsupport.MustModelSelection("anthropic", "claude-test")},
		stores,
		"sha256:0000000000000000000000000000000000000000000000000000000000000000",
		testsupport.CurrentDistribution(t),
		testDistributionPreset(t),
	)
	cfg.modelProviders = longContextResolver(client)
	cfg.userHome = home
	cfg.defaultWorkspacePath = home
	cfg.maintenance = noMaintenance{}
	cfg.processRunner = testsupport.NewProcessRunner(t, cfg.deployment, disttest.TempDirectory(t))
	host, api := buildProtocolRuntime(t, cfg, home)
	defer func() {
		if closeErr := host.Close(); closeErr != nil {
			t.Errorf("close runtime: %v", closeErr)
		}
	}()
	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ProtocolVersion: new(protocol.Version),
	})
	activateContinuityCompaction(t, host)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home}, Title: "mid-run compaction",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, sequence, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input: []protocol.InputBlock{{
			Type: protocol.ContentBlockText,
			Text: "Exercise one long Tool loop without ending the Run.",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	events := waitForRunEvents(t, collectRunEvents(sequence), "long compacting Run")
	finished, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != protocol.RunStatusFinished || finished.Outcome == nil ||
		finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("Run = %+v, want completed", finished)
	}
	if summary, found := compactionSummaryFromEvents(events); !found || summary != longContextCompactionSummary {
		t.Fatalf("Run compaction summary = %q/%t, want %q", summary, found, longContextCompactionSummary)
	}
	second, secondSequence, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input: []protocol.InputBlock{{
			Type: protocol.ContentBlockText,
			Text: "Continue from the compacted history in a fresh Run.",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(secondSequence), "post-compaction fresh Run")
	secondFinished, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: second.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if secondFinished.Status != protocol.RunStatusFinished || secondFinished.Outcome == nil ||
		secondFinished.Outcome.Type != runoutcome.Completed {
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
	for index, catalog := range catalogs {
		if catalog == "" || catalog != catalogs[0] {
			t.Fatalf("main call %d deferred catalog = %q, want the same frozen catalog before and after compaction", index+1, catalog)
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
	if len(history) >= 1+2*modelCallsBeforeMidRunCompaction ||
		!strings.HasPrefix(history[0].Text(), "[Earlier conversation summary]") ||
		history[len(history)-1].Text() != "long Run completed after compaction" {
		t.Fatalf("durable history was not compacted in place: %#v", history)
	}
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
	caller := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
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
	})}
	host, api, _ := openLongContextRuntime(t, caller)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	activateContinuityCompaction(t, host)
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home},
	})
	if err != nil {
		t.Fatal(err)
	}
	started, sequence, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Keep working until context preparation is needed."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	events := collectRunEvents(sequence)
	select {
	case <-preparing:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("the Run did not begin context preparation")
	}
	run, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.SteerRun(ctx, protocol.SteerRunRequest{
		RunID: started.RunID, ExpectedSegmentID: run.ActiveSegmentID,
		Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: steer}},
	}); err != nil {
		t.Fatal(err)
	}
	releasePreparation()
	waitForRunEvents(t, events, "steering during context preparation")
	run, err = api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if run.Outcome == nil {
		t.Fatal("the steered Run did not finish")
	}
	if run.Outcome.Type != runoutcome.Completed {
		t.Fatalf("the steered Run ended with %s: %q, error=%+v, loss=%+v", run.Outcome.Type, run.Outcome.Detail, run.Outcome.Error, run.Outcome.Loss)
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

// The long-context fixtures declare their window so the 80% trigger fires once,
// well inside one summary portion. The unknown-model default lands where the
// transcript straddles the portion size.
func longContextResolver(client chatclient.Client) staticTestChatResolver {
	return staticTestChatResolver{client: &client, pricing: testsupport.Unpriced(), metadata: &catalog.Model{
		ID: "claude-test", ToolCall: true, Limits: catalog.Limits{ContextWindow: 100_000},
		Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
	}}
}

func openLongContextRuntime(t *testing.T, model chat.Model) (*Instance, *delivery.Handler, *persistence.Bundle) {
	t.Helper()
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: os.Getenv("FLAME_HOME"), ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatalf("open persistence: %v", err)
	}
	cfg := protocolRuntimeConfig(t, stores, model)
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatalf("build chat client: %v", err)
	}
	cfg.modelProviders = longContextResolver(client)
	host, api := buildProtocolRuntime(t, cfg, stores.DataDirectory)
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
		for _, fact := range []string{"call_goal_01", string(builtincontract.GetGoal), "arguments={}", "error=false"} {
			if !strings.Contains(transcript, fact) {
				return nil, fmt.Errorf("compaction input lost tool execution fact %q", fact)
			}
		}
		l.summaryCalls++
		l.summaryAtMainCalls = append(l.summaryAtMainCalls, l.mainCalls)
		return completedTextResponse(longContextCompactionSummary), nil
	}
	l.mainCalls++
	catalog, err := deferredCatalogOf(request)
	if err != nil {
		return nil, err
	}
	l.catalogs = append(l.catalogs, catalog)
	if l.mainCalls <= modelCallsBeforeMidRunCompaction {
		if !hasToolDefinition(request.Tools, string(builtincontract.GetGoal)) {
			return nil, fmt.Errorf("main model request does not expose %s", builtincontract.GetGoal)
		}
		call := chat.ToolCall{
			ID: fmt.Sprintf("call_goal_%02d", l.mainCalls), Name: string(builtincontract.GetGoal), Arguments: `{}`,
		}
		message := chat.NewAssistantMessage(
			chat.NewTextPart(modelContextPressurePayload),
			chat.NewToolCallPart(call),
		)
		return chat.NewResponse(&chat.Output{
			Message: &message, FinishReason: chat.FinishReasonToolCalls,
		}, nil)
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
	l.compactedMainCalls++
	return completedTextResponse("long Run completed after compaction"), nil
}

func (l *longContextModel) Stream(
	ctx context.Context,
	request *chat.Request,
) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(l.Call(ctx, request))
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
	return &chat.Response{Output: &chat.Output{
		Message: &message, FinishReason: chat.FinishReasonStop,
	}}
}

func compactionSummaryFromEvents(events []protocol.RunEvent) (string, bool) {
	for _, event := range events {
		if event.Event.Item != nil && event.Event.Item.Type == protocol.ItemTypeCompaction {
			return event.Event.Item.Summary, true
		}
	}
	return "", false
}
