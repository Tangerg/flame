package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/goals"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/testsupport"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginservices"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func activateWorkflow(r *poMCPRuntime, source, key, role, id string) *installedFixture {
	r.t.Helper()
	p := r.installAndInspect(source, fixtureCommandKey(key+"-install"))
	r.must(delivery.PluginsSetEnablement, r.enablement(p.ID, true), fixtureCommandKey(key+"-enable"))
	p = r.pluginInstallation(p.ID)
	r.must(delivery.BindingsChoose, r.choose(role, p.ID, id), fixtureCommandKey(key+"-select"))
	return p
}

func installWorkflowAuthors(t *testing.T, r *poMCPRuntime, name, role, id string) (*installedFixture, func() *installedFixture) {
	t.Helper()
	install := func(source, key string) *installedFixture {
		return activateWorkflow(r, source, key, role, id)
	}
	source := filepath.Join(firstPartyPackages, name)
	first := install(source, name+"-a")
	return first, func() *installedFixture {
		second := filepath.Join(t.TempDir(), name)
		if err := os.CopyFS(second, os.DirFS(source)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(second, "edition.txt"), []byte("second authored edition"), 0600); err != nil {
			t.Fatal(err)
		}
		authorPluginPackage(t, second)
		return install(second, name+"-b")
	}
}

func TestExistingWorkflowsRetainTheirOriginalAuthors(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	calls := r.application.delivery.PluginCalls.(*pluginservices.CommandCalls)
	ctx := t.Context()
	selectedAuthor := func(t *testing.T, author func(context.Context) (plugin.BindingChoice, bool, error), want *installedFixture) plugin.BindingChoice {
		t.Helper()
		choice, selected, err := author(ctx)
		if err != nil || !selected || choice.Installation.String() != want.ID {
			t.Fatalf("selected author = %+v, %t, %v", choice, selected, err)
		}
		return choice
	}
	t.Run("plan", func(t *testing.T) {
		first, chooseSecond := installWorkflowAuthors(t, r, "plans", planworkflow.Reference, "plan-workflow")
		proposal := planworkflow.Proposal{Steps: []planworkflow.Step{{Description: "check originally proposed steps", Status: planworkflow.PlanStatusPending}}}
		author := selectedAuthor(t, calls.PlanAuthor, first)
		issued, err := calls.AuthorPlan(ctx, author, proposal)
		if err != nil {
			t.Fatal(err)
		}
		second := chooseSecond()
		if _, err := calls.ReviewPlan(ctx, author, issued); err != nil {
			t.Fatalf("selection change withdrew the still-admitted original: %v", err)
		}
		r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, false), "withdraw-original-plan")
		if _, err := calls.ReviewPlan(ctx, author, issued); !errors.Is(err, plugin.ErrUnavailable) {
			t.Fatalf("replacement reviewed original: %v", err)
		}
		if _, err := calls.AuthorPlan(ctx, selectedAuthor(t, calls.PlanAuthor, second), proposal); err != nil {
			t.Fatalf("the selected provider could not author a new plan: %v", err)
		}
	})
	t.Run("goal", func(t *testing.T) {
		first, chooseSecond := installWorkflowAuthors(t, r, "goals", goalworkflow.Reference, "goal-workflow")
		create := goalworkflow.Request{Signal: goalworkflow.Start, Objective: "capture the original owner"}
		author := selectedAuthor(t, calls.GoalAuthor, first)
		issued, err := calls.DecideGoal(ctx, author, create)
		if err != nil || issued.Next == nil {
			t.Fatalf("first author issued %+v, %v", issued, err)
		}
		next := goalworkflow.Request{Signal: goalworkflow.NextRun, Current: issued.Next, Ordinal: 1}
		second := chooseSecond()
		round, err := calls.DecideGoal(ctx, author, next)
		if err != nil || round.Instructions == "" {
			t.Fatalf("the original author did not continue its goal: %+v, %v", round, err)
		}
		r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, false), "withdraw-original-goal")
		if _, err := calls.DecideGoal(ctx, author, next); !errors.Is(err, plugin.ErrUnavailable) {
			t.Fatalf("replacement advanced original goal: %v", err)
		}
		session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, r.api, t.TempDir())}})
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		original, err := (goal.Snapshot{Author: author, SessionID: testsupport.MustSessionID(session.ID), CreatedAt: now}).Publish(*issued.Next, testsupport.MustIncarnation("original-goal"), now)
		if err != nil {
			t.Fatal(err)
		}
		initial, err := goal.Unwritten(testsupport.MustSessionID(session.ID))
		if err != nil {
			t.Fatal(err)
		}
		opening, err := goal.NewReplacement(initial.Version(), original)
		if err != nil {
			t.Fatal(err)
		}
		store := cfg.stores.Goals
		if ok, err := store.Save(ctx, opening); err != nil || !ok {
			t.Fatalf("original goal commit: %t %v", ok, err)
		}
		settler, err := goals.NewRunSettler(store, func(invalidation.Notice) {})
		if err != nil {
			t.Fatal(err)
		}
		draft := run.Draft{
			SessionID: original.SessionID(), RunID: testsupport.MustRunID("run_original_receipt"),
			SegmentID:      testsupport.MustSegmentID("seg_original_receipt"),
			ModelSelection: testsupport.MustModelSelection("anthropic", "claude-test"),
			GoalRevision:   1, GoalIncarnationID: original.IncarnationID(), CreatedAt: now,
		}
		started, err := run.Admit(draft)
		if err != nil {
			t.Fatal(err)
		}
		finished, err := started.Replace().Terminate(run.Termination{
			Ending:      run.Failed{Failure: run.Failure{Kind: run.FailureInternal}},
			FinishedAt:  now.Add(time.Second),
			MessageMark: run.MessageMarkAt(0),
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := cfg.stores.Transactor(ctx, func(ctx context.Context) error {
			if err := cfg.stores.Runs.Admit(ctx, draft); err != nil {
				return err
			}
			return cfg.stores.Runs.Terminalize(ctx, finished, "")
		}); err != nil {
			t.Fatal(err)
		}
		if err := settler.Drain(ctx, store, calls, testsupport.MustSessionID(session.ID)); !errors.Is(err, plugin.ErrUnavailable) {
			t.Fatalf("substitute consumed a pending receipt: %v", err)
		}
		if p, found, err := store.PendingGoalRun(ctx, original.SessionID()); err != nil || !found || !p.Owns(original.Version()) {
			t.Fatalf("lost original receipt: %+v %t %v", p, found, err)
		}
		if created, err := calls.DecideGoal(ctx, selectedAuthor(t, calls.GoalAuthor, second), create); err != nil || created.Next == nil {
			t.Fatalf("the selected provider could not start a new goal: %+v, %v", created, err)
		}
		r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, true), fixtureCommandKey("restore-original-goal"))
		if err := settler.Drain(ctx, store, calls, testsupport.MustSessionID(session.ID)); err != nil {
			t.Fatal(err)
		}
		head, err := store.Get(ctx, testsupport.MustSessionID(session.ID))
		if err != nil {
			t.Fatal(err)
		}
		paused, found := head.Goal()
		if !found || paused.IncarnationID() != original.IncarnationID() || paused.Revision() != 2 || paused.Status() != goal.StatusPaused || paused.Reason().Code() != goalworkflow.GoalReasonRunNotCompleted || paused.Used().Runs != 1 {
			t.Fatalf("the original author did not consume its own terminal evidence: %+v", paused.Snapshot())
		}
		if err := cfg.stores.Runs.Terminalize(ctx, finished, ""); err == nil {
			t.Fatal("the same Run boundary committed twice")
		}
		if _, pending, err := store.PendingGoalRun(ctx, testsupport.MustSessionID(session.ID)); err != nil || pending {
			t.Fatalf("the same receipt was payable twice: %t %v", pending, err)
		}
		terminal := goalworkflow.Request{Signal: goalworkflow.TerminalRun, Current: issued.Next, Outcome: runoutcome.Failed}
		settled, err := calls.DecideGoal(ctx, author, terminal)
		if err != nil || settled.Next == nil || settled.Next.Reason != goalworkflow.GoalReasonRunNotCompleted {
			t.Fatalf("original author did not resume its receipt: %+v %v", settled, err)
		}
		for _, invalid := range []goalworkflow.Request{
			{Signal: goalworkflow.TerminalRun, Current: issued.Next},
			{Signal: goalworkflow.Pause, Current: issued.Next, Reason: goalworkflow.GoalReasonRunNotCompleted},
		} {
			d, err := calls.DecideGoal(ctx, author, invalid)
			if err != nil || d.Refusal != goalworkflow.Invalid || d.Next != nil {
				t.Errorf("%s without supporting evidence produced %+v (%v)", invalid.Signal, d, err)
			}
		}

	})
}
