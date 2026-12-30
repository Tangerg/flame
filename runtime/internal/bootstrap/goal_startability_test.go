package bootstrap

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestGoalContinuesAfterEarlierManualQuestionIsCanceled(t *testing.T) {
	t.Setenv("FLAME_HOME", disttest.TempDirectory(t))
	model := newLifecycleModel()
	host, api, _ := openProtocolRuntime(t, model)
	poMCPActivate(&poMCPRuntime{t: t, Instance: host, api: api}, filepath.Join(firstPartyPackages, "goals"))
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, t.TempDir()), Title: "manual question before Goal",
	}})
	if err != nil {
		t.Fatal(err)
	}
	manual, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Ask before continuing."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, model.firstCallStarted, "manual model call")
	close(model.releaseFirstCall)
	awaitBoundary(t, events, "manual question boundary")
	waiting, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, manual.RunID))
	if err != nil || waiting.Run.Status != protocol.RunStatusWaiting {
		t.Fatalf("manual Run = %+v, %v; want waiting", waiting, err)
	}
	started, err := api.command[*protocol.Goal](ctx, "goals.start", protocol.StartGoalRequest{
		SessionKey: session.Key(), SlotVersion: emptyGoalSlot(t, api, session.Key()).Version, Objective: "Continue after the earlier manual question is settled.",
		Model: &protocol.SessionModel{Provider: "anthropic", Model: "claude-test"},
	})
	if err != nil || started.Status != protocol.GoalActive {
		t.Fatalf("Goal start = %+v, %v", started, err)
	}
	if _, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, api, manual.RunID, "continue with the Goal")); err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, model.resumedCallStarted, "first Goal-owned model call")
	page, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID})
	if err != nil || len(page.Data) != 2 {
		t.Fatalf("Runs after manual cancellation = %+v, %v; want the manual and Goal Runs", page, err)
	}
	request := session.Key()
	if _, err := api.command[*protocol.Goal](ctx, "goals.stop", started.GoalTarget); err != nil {
		t.Fatal(err)
	}
	stopped, err := api.query[*protocol.GoalSlot](ctx, "goals.get", request)
	if err != nil || stopped.Current == nil || stopped.Current.Status != protocol.GoalPaused || stopped.Current.Used.Runs != 1 {
		t.Fatalf("Goal after Stop = %+v, %v; want paused with only the Goal-owned Run charged", stopped, err)
	}

	// The stopped Goal never produced a visible Item. It must remain
	// observable once a later turn takes its place on the Session card.
	goalRun := page.Data[0].ID
	close(model.releaseResumedCall)
	latest, updates, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "A new manual turn"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, updates, "the new manual turn")
	view, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID, RootRunID: goalRun})
	if err != nil {
		t.Fatal(err)
	}
	if view.Info.LastRootID() != latest.RunID || len(view.Items.Data) != 0 || len(view.Items.Runs) != 2 || view.Items.Runs[0].ID != goalRun {
		t.Fatalf("stopped Goal %q after new turn %q: got %d Runs and %d Items", goalRun, latest.RunID, len(view.Items.Runs), len(view.Items.Data))
	}
}

func TestGoalWaitsWhenAManualRunWinsAdmission(t *testing.T) {
	model := newLifecycleModel()
	catalog := &goalAdmissionCatalog{
		modelProviders: scriptedProviders{model: model},
		entered:        make(chan struct{}),
		proceed:        make(chan struct{}),
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = catalog
	runtime := poMCPOpen(t, cfg)
	poMCPActivate(runtime, filepath.Join(firstPartyPackages, "goals"))
	allowGoal := sync.OnceFunc(func() { close(catalog.proceed) })
	defer allowGoal()
	ctx, stop := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer stop()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Goal competes with manual Run"}})
	if err != nil {
		t.Fatal(err)
	}
	started, err := runtime.api.command[*protocol.Goal](context.WithValue(ctx, goalAdmissionKey{}, true), "goals.start", protocol.StartGoalRequest{
		SessionKey: session.Key(), SlotVersion: emptyGoalSlot(t, runtime.api, session.Key()).Version, Objective: "Continue after the competing manual Run.",
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, catalog.entered, "Goal preparation after observing availability")

	manual, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Ask before continuing."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, model.firstCallStarted, "competing manual model call")
	close(model.releaseFirstCall)
	awaitBoundary(t, events, "competing manual question boundary")
	parked, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, runtime.api, manual.RunID))
	if err != nil || parked.Run.Status != protocol.RunStatusWaiting {
		t.Fatalf("manual Run = %+v, %v, want waiting", parked, err)
	}

	// The parked Run holds the durable slot. The Goal's attempted admission
	// releases its in-memory reservation after detecting that conflict.
	changed := runtime.application.admissions.Changes()
	allowGoal()
	waitForSignal(t, changed, "Goal to release its conflicting admission")
	requireActive := func() {
		t.Helper()
		current, err := runtime.api.query[*protocol.GoalSlot](ctx, "goals.get", session.Key())
		if err != nil || current.Current == nil || current.Current.Status != protocol.GoalActive {
			t.Fatalf("Goal = %+v, %v, want active across the admission conflict", current, err)
		}
	}
	requireActive()
	if _, err := runtime.api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, runtime.api, manual.RunID, "")); err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, model.resumedCallStarted, "Goal to claim the released admission")
	requireActive()
	if _, err := runtime.api.command[*protocol.Goal](ctx, "goals.stop", started.GoalTarget); err != nil {
		t.Fatal(err)
	}
}

type goalAdmissionKey struct{}

type goalAdmissionCatalog struct {
	modelProviders
	entered, proceed chan struct{}
	paused           atomic.Bool
}

func (c *goalAdmissionCatalog) Offers(ctx context.Context, id string) (map[string]models.Offer, error) {
	if ctx.Value(goalAdmissionKey{}) != nil && c.paused.CompareAndSwap(false, true) {
		close(c.entered)
		select {
		case <-c.proceed:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return c.modelProviders.Offers(ctx, id)
}
