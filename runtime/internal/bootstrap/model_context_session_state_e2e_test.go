package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/goalworkflow"
	"github.com/Tangerg/flame/packages/go-sdk/planworkflow"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"

	builtincontract "github.com/Tangerg/flame/packages/go-sdk/builtin"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	executionadapter "github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"

	plandomain "github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestRuntimeCompactionKeepsOnlyTheCurrentSessionPlan(t *testing.T) {
	model := &planChangingLongContextModel{}
	stores, runtime, ctx, home := newSessionStateE2ERuntime(t, model)
	api := runtime.api
	sessionID := createSessionWithInitialPlan(t, stores, runtime, ctx, home, "Plan replacement across compaction")
	started, sequence, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: sessionID,
		Input: []protocol.ContentBlock{{
			Type: protocol.ContentBlockText,
			Text: "Replace the Plan, then keep this Run alive across context compaction.",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(sequence), "Plan-changing compacting Run")
	finished, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != protocol.RunStatusFinished || finished.Outcome == nil ||
		finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("Run = %+v, want completed", finished)
	}
	mainCalls, summaryCalls, staleSeen, currentSeen := model.Snapshot()
	if mainCalls != modelCallsBeforeMidRunCompaction+1 || summaryCalls != 1 || staleSeen || !currentSeen {
		t.Fatalf(
			"post-compaction model context = main:%d summary:%d stale:%t current:%t",
			mainCalls,
			summaryCalls,
			staleSeen,
			currentSeen,
		)
	}
	currentPlan, err := api.GetPlan(ctx, protocol.GetPlanRequest{SessionID: sessionID})
	if err != nil {
		t.Fatal(err)
	}
	if currentPlan.State == nil || len(currentPlan.State.Steps) != 1 ||
		currentPlan.State.Steps[0].Description != currentPlanText {
		t.Fatalf("durable Plan = %+v, want current replacement", currentPlan)
	}
}

func TestActiveGoalAndPlanStayCurrentAcrossLongRunCompaction(t *testing.T) {
	model := newGoalAndPlanLongContextModel()
	defer model.releaseOpeningCall()
	stores, runtime, ctx, home := newSessionStateE2ERuntime(t, model)
	api := runtime.api
	activateWorkflow(runtime, filepath.Join(firstPartyPackages, "goals"), "compaction-goal", goalworkflow.Reference, "goal-workflow")
	sessionID := createSessionWithInitialPlan(t, stores, runtime, ctx, home, "Goal and Plan compaction ownership")
	startedGoal, err := api.StartGoal(ctx, protocol.StartGoalRequest{
		SessionID: sessionID,
		Objective: goalAcrossCompactionObjective,
		Provider:  "anthropic",
		Model:     "claude-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if startedGoal.Status != protocol.GoalActive || startedGoal.Objective != goalAcrossCompactionObjective {
		t.Fatalf("started Goal = %+v", startedGoal)
	}
	waitForSignal(t, model.openingCallArrived, "Goal-owned opening model call")
	durableGoal, found, err := readBootstrapGoal(ctx, stores.Goals, sessionID)
	if err != nil || !found {
		t.Fatalf("durable active Goal found=%t error=%v", found, err)
	}
	if durableGoal.Objective() != goalAcrossCompactionObjective ||
		string(durableGoal.Status()) != string(protocol.GoalActive) ||
		durableGoal.IncarnationID().IsZero() {
		t.Fatalf("durable active Goal = %+v", durableGoal)
	}
	settlementCtx, cancel := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancel()
	_, changes, err := api.SubscribeRuntime(settlementCtx, protocol.RuntimeSubscribeRequest{
		Topics: []protocol.RuntimeTopic{protocol.TopicGoalsChanged},
	})
	if err != nil {
		t.Fatal(err)
	}
	model.releaseOpeningCall()

	cleared := false
	for event, eventErr := range changes {
		if eventErr != nil {
			t.Fatal(eventErr)
		}
		if event.Type != protocol.RuntimeGoalsChanged || !slices.Contains(event.SessionIDs, sessionID) {
			continue
		}
		current, getErr := api.GetGoal(settlementCtx, protocol.GetGoalRequest{SessionID: sessionID})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if current == nil {
			cleared = true
			break
		}
	}
	if !cleared {
		current, readErr := api.GetGoal(ctx, protocol.GetGoalRequest{SessionID: sessionID})
		runs, listErr := api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: sessionID})
		var outcome *protocol.RunOutcome
		if listErr == nil && len(runs.Data) > 0 {
			outcome = runs.Data[0].Outcome
		}
		t.Fatalf("no Goal change reconciled the cleared Goal: stream=%v goal=%+v read=%v outcome=%+v list=%v",
			settlementCtx.Err(), current, readErr, outcome, listErr)
	}
	mainCalls, summaryCalls, summaryAtMainCalls, stateChecks := model.Snapshot()
	if mainCalls != modelCallsBeforeMidRunCompaction+2 ||
		summaryCalls != 1 || len(summaryAtMainCalls) != 1 ||
		summaryAtMainCalls[0] < 2 || summaryAtMainCalls[0] > modelCallsBeforeMidRunCompaction ||
		!stateChecks.all() {
		t.Fatalf(
			"Goal/Plan model context = main:%d summary:%d boundary:%v checks:%+v",
			mainCalls,
			summaryCalls,
			summaryAtMainCalls,
			stateChecks,
		)
	}
	planState, err := stores.Plan.State(ctx, testsupport.MustSessionID(sessionID))
	if err != nil {
		t.Fatal(err)
	}
	steps := planState.Steps()
	committedPlan, committed := planState.State()
	if !committed || committedPlan.Revision() != 2 || len(steps) != 1 || steps[0].Description != currentPlanText {
		t.Fatalf("durable Plan state = version:%s steps:%+v", planState.Version(), steps)
	}
}

type sessionStateE2EModel interface {
	chat.Model
	chat.Streamer
}

func newSessionStateE2ERuntime(
	t *testing.T,
	model sessionStateE2EModel,
) (*persistence.Bundle, *poMCPRuntime, context.Context, string) {
	t.Helper()
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testsupport.Must(composeConfig(
		config.Settings{DefaultSelection: testsupport.MustModelSelection("anthropic", "claude-test")},
		stores,
		"sha256:0000000000000000000000000000000000000000000000000000000000000000",
		testsupport.CurrentDistribution(t),
		testDistributionPreset(t),
	))
	cfg.modelProviders = testChatResolver(client)
	cfg.userHome = home
	cfg.defaultWorkspacePath = home
	cfg.maintenance = noMaintenance{}
	cfg.processRunner = testsupport.NewProcessRunner(t, cfg.deployment, disttest.TempDirectory(t))
	host, api := buildProtocolRuntime(t, cfg, home)
	fixture := &poMCPRuntime{t: t, Instance: host, api: api}
	t.Cleanup(func() {
		if closeErr := host.Close(); closeErr != nil {
			t.Errorf("close runtime: %v", closeErr)
		}
	})
	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ProtocolVersion: new(protocol.Version),
	})
	return stores, fixture, ctx, home
}

func createSessionWithInitialPlan(
	t *testing.T,
	stores *persistence.Bundle,
	runtime *poMCPRuntime,
	ctx context.Context,
	home string,
	title string,
) string {
	t.Helper()
	plans := activateWorkflow(runtime, filepath.Join(firstPartyPackages, "plans"), "compaction-plan", planworkflow.Reference, "plan-workflow")
	runtime.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{
		Role: pluginsdk.CompactionReference, InstallationID: plans.ID, Contribution: "plan-compaction",
	}, "select-plan-compaction")
	session, err := runtime.api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home}, Title: title,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mustPlanCoordinator(sessions.PlanDependencies{Store: stores.Plan, Now: time.Now}).Replace(
		ctx,
		testsupport.MustSessionID(session.ID),
		[]plandomain.Step{{Description: stalePlanText, Status: plandomain.StatusInProgress}},
	); err != nil {
		t.Fatal(err)
	}
	return session.ID
}

const (
	goalAcrossCompactionObjective = "preserve the exact active Goal while replacing the Plan across compaction"
	stalePlanText                 = "stale frozen Plan"
	currentPlanText               = "current durable Plan"
)

type goalAndPlanStateChecks struct {
	openingGoalAndPlan bool
	updatedBeforeFold  bool
	updatedAfterFold   bool
	completingGoal     bool
}

func (g goalAndPlanStateChecks) all() bool {
	return g.openingGoalAndPlan && g.updatedBeforeFold && g.updatedAfterFold && g.completingGoal
}

type goalAndPlanLongContextModel struct {
	mu                     sync.Mutex
	mainCalls              int
	summaryCalls           int
	summaryAtMainCalls     []int
	checks                 goalAndPlanStateChecks
	openingCallArrived     chan struct{}
	openingCallArrivedOnce sync.Once
	openingCallRelease     chan struct{}
	openingCallReleaseOnce sync.Once
}

func newGoalAndPlanLongContextModel() *goalAndPlanLongContextModel {
	return &goalAndPlanLongContextModel{
		openingCallArrived: make(chan struct{}),
		openingCallRelease: make(chan struct{}),
	}
}

func (g *goalAndPlanLongContextModel) Call(
	ctx context.Context,
	request *chat.Request,
) (*chat.Response, error) {
	g.mu.Lock()
	if isCompactionRequest(request) {
		g.summaryCalls++
		g.summaryAtMainCalls = append(g.summaryAtMainCalls, g.mainCalls)
		g.mu.Unlock()
		return completedTextResponse("## Progress\nThe long autonomous Tool loop reached its context boundary."), nil
	}
	g.mainCalls++
	call := g.mainCalls
	g.mu.Unlock()

	switch {
	case call == 1:
		return g.opening(ctx, request)
	case call <= modelCallsBeforeMidRunCompaction:
		if call == 2 {
			g.recordCheck(func(checks *goalAndPlanStateChecks) {
				checks.updatedBeforeFold = requestContainsText(request, goalAcrossCompactionObjective) &&
					!requestContainsText(request, stalePlanText) &&
					requestContainsText(request, currentPlanText)
			})
		}
		return toolCallResponse(chat.ToolCall{
			ID: fmt.Sprintf("call_active_goal_%02d", call), Name: string(builtincontract.GetGoal), Arguments: `{}`,
		}, modelContextPressurePayload), nil
	case call == modelCallsBeforeMidRunCompaction+1:
		g.recordCheck(func(checks *goalAndPlanStateChecks) {
			checks.updatedAfterFold = requestContainsText(request, goalAcrossCompactionObjective) &&
				requestContainsText(request, "Status: active") &&
				!requestContainsText(request, stalePlanText) &&
				requestContainsText(request, currentPlanText)
		})
		return toolCallResponse(chat.ToolCall{
			ID: "call_report_compacted_goal", Name: string(builtincontract.ReportGoalOutcome), Arguments: `{"outcome":"completed"}`,
		}), nil
	default:
		g.recordCheck(func(checks *goalAndPlanStateChecks) {
			checks.completingGoal = requestContainsText(request, goalAcrossCompactionObjective) &&
				requestContainsText(request, "Status: complete") &&
				requestContainsText(request, currentPlanText)
		})
		return completedTextResponse("The autonomous Goal is complete after compaction."), nil
	}
}

// opening announces the first call, waits for the test's release, records that
// the Goal and the stale Plan reached the model, and replaces the Plan.
func (g *goalAndPlanLongContextModel) opening(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	g.openingCallArrivedOnce.Do(func() { close(g.openingCallArrived) })
	select {
	case <-g.openingCallRelease:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	g.recordCheck(func(checks *goalAndPlanStateChecks) {
		checks.openingGoalAndPlan = requestContainsText(request, goalAcrossCompactionObjective) &&
			requestContainsText(request, "Status: active") &&
			requestContainsText(request, stalePlanText)
	})
	return toolCallResponse(chat.ToolCall{
		ID:        "call_goal_set_current_plan",
		Name:      string(builtincontract.SetPlan),
		Arguments: `{"steps":[{"description":"` + currentPlanText + `","status":"in_progress"}]}`,
	}, modelContextPressurePayload), nil
}

func (g *goalAndPlanLongContextModel) Stream(
	ctx context.Context,
	request *chat.Request,
) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(g.Call(ctx, request))
}

func (g *goalAndPlanLongContextModel) recordCheck(update func(*goalAndPlanStateChecks)) {
	g.mu.Lock()
	update(&g.checks)
	g.mu.Unlock()
}

func (g *goalAndPlanLongContextModel) releaseOpeningCall() {
	g.openingCallReleaseOnce.Do(func() { close(g.openingCallRelease) })
}

func (g *goalAndPlanLongContextModel) Snapshot() (
	mainCalls int,
	summaryCalls int,
	summaryAtMainCalls []int,
	checks goalAndPlanStateChecks,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.mainCalls, g.summaryCalls, append([]int(nil), g.summaryAtMainCalls...), g.checks
}

type planChangingLongContextModel struct {
	mu           sync.Mutex
	mainCalls    int
	summaryCalls int
	staleSeen    bool
	currentSeen  bool
}

func (p *planChangingLongContextModel) Call(
	_ context.Context,
	request *chat.Request,
) (*chat.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if isCompactionRequest(request) {
		if !requestContainsText(request, "## Open steps and blockers") {
			return nil, errors.New("utility request did not use the installed Plan compaction instructions")
		}
		p.summaryCalls++
		return completedTextResponse("## Open steps and blockers\nThe active Tool loop reached its context boundary."), nil
	}
	p.mainCalls++
	switch {
	case p.mainCalls == 1:
		if !requestContainsText(request, stalePlanText) {
			return nil, fmt.Errorf("opening model context does not contain the seeded Plan")
		}
		return toolCallResponse(chat.ToolCall{
			ID:        "call_set_current_plan",
			Name:      string(builtincontract.SetPlan),
			Arguments: `{"steps":[{"description":"` + currentPlanText + `","status":"in_progress"}]}`,
		}, modelContextPressurePayload), nil
	case p.mainCalls <= modelCallsBeforeMidRunCompaction:
		if p.mainCalls == 2 &&
			(requestContainsText(request, stalePlanText) || !requestContainsText(request, currentPlanText)) {
			return nil, fmt.Errorf("second model call did not replace the opening Plan snapshot")
		}
		return toolCallResponse(chat.ToolCall{
			ID: fmt.Sprintf("call_goal_after_plan_%02d", p.mainCalls), Name: string(builtincontract.GetGoal), Arguments: `{}`,
		}, modelContextPressurePayload), nil
	default:
		p.staleSeen = requestContainsText(request, stalePlanText)
		p.currentSeen = requestContainsText(request, currentPlanText)
		return completedTextResponse("Plan remained current across compaction."), nil
	}
}

func (p *planChangingLongContextModel) Stream(
	ctx context.Context,
	request *chat.Request,
) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(p.Call(ctx, request))
}

func (p *planChangingLongContextModel) Snapshot() (
	mainCalls int,
	summaryCalls int,
	staleSeen bool,
	currentSeen bool,
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mainCalls, p.summaryCalls, p.staleSeen, p.currentSeen
}

func requestContainsText(request *chat.Request, text string) bool {
	for _, message := range request.Messages {
		if strings.Contains(message.Text(), text) {
			return true
		}
	}
	return false
}

var modelContextPressurePayload = strings.Repeat("context ", 4_200)

func toolCallResponse(call chat.ToolCall, text ...string) *chat.Response {
	parts := make([]chat.Part, 0, len(text)+1)
	for _, value := range text {
		parts = append(parts, chat.NewTextPart(value))
	}
	parts = append(parts, chat.NewToolCallPart(call))
	message := chat.NewAssistantMessage(parts...)
	return &chat.Response{Output: &chat.Output{
		Message: &message, FinishReason: chat.FinishReasonToolCalls,
	}}
}

func TestPlanChangeKeepsEveryEarlierMessageACachePrefix(t *testing.T) {
	model := &prefixRecordingPlanModel{}
	stores, runtime, ctx, home := newSessionStateE2ERuntime(t, model)
	api := runtime.api
	sessionID := createSessionWithInitialPlan(t, stores, runtime, ctx, home, "Plan change and the cache prefix")
	_, sequence, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: sessionID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Replace the Plan once."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(sequence), "Plan-changing Run")
	requests := model.Requests()
	if len(requests) != 2 {
		t.Fatalf("main model calls = %d, want 2", len(requests))
	}
	for call, request := range requests {
		for index, message := range request.Messages {
			if index > 0 && message.Role == chat.RoleSystem {
				t.Fatalf("call %d message %d is a System message the provider would hoist ahead of the conversation", call+1, index)
			}
		}
	}
	first, firstTail := splitRuntimeTail(requests[0].Messages)
	second, secondTail := splitRuntimeTail(requests[1].Messages)
	if !messagesContainText(firstTail, stalePlanText) || messagesContainText(first, stalePlanText) {
		t.Fatal("the opening Plan is not confined to the first call's tail")
	}
	if !messagesContainText(secondTail, currentPlanText) || messagesContainText(second, currentPlanText) || messagesContainText(requests[1].Messages, stalePlanText) {
		t.Fatal("the replaced Plan is not confined to the second call's tail")
	}
	if len(second) <= len(first) {
		t.Fatalf("second call context has %d messages, want more than the first call's %d", len(second), len(first))
	}
	for index := range first {
		if first[index].Text() != second[index].Text() || first[index].Role != second[index].Role {
			t.Fatalf("message %d changed between calls; the cached prefix was rewritten", index)
		}
	}
}

func splitRuntimeTail(messages []chat.Message) (context, tail []chat.Message) {
	end := len(messages)
	for end > 0 {
		text := messages[end-1].Text()
		if !strings.HasPrefix(text, executionadapter.RuntimeContextOpening(executionadapter.RuntimeContextSessionGoal)) &&
			!strings.HasPrefix(text, executionadapter.RuntimeContextOpening(executionadapter.RuntimeContextSessionPlan)) &&
			!strings.HasPrefix(text, executionadapter.RuntimeContextOpening(executionadapter.RuntimeContextDeferredTools)) {
			break
		}
		end--
	}
	return messages[:end], messages[end:]
}

func messagesContainText(messages []chat.Message, text string) bool {
	for _, message := range messages {
		if strings.Contains(message.Text(), text) {
			return true
		}
	}
	return false
}

type prefixRecordingPlanModel struct {
	mu       sync.Mutex
	requests []*chat.Request
}

func (p *prefixRecordingPlanModel) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if isCompactionRequest(request) {
		return nil, fmt.Errorf("unexpected compaction request")
	}
	p.requests = append(p.requests, request.Clone())
	if len(p.requests) == 1 {
		return toolCallResponse(chat.ToolCall{
			ID:        "call_replace_plan",
			Name:      string(builtincontract.SetPlan),
			Arguments: `{"steps":[{"description":"` + currentPlanText + `","status":"in_progress"}]}`,
		}), nil
	}
	return completedTextResponse("Plan replaced."), nil
}

func (p *prefixRecordingPlanModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(p.Call(ctx, request))
}

func (p *prefixRecordingPlanModel) Requests() []*chat.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*chat.Request(nil), p.requests...)
}
