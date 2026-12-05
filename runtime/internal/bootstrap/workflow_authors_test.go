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

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/goalworkflow"
	"github.com/Tangerg/flame/packages/go-sdk/planworkflow"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginservices"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

func activateWorkflow(r *poMCPRuntime, source, key, role, id string) *protocol.PluginInstallation {
	r.t.Helper()
	p := r.installAndInspect(source, key+"-install")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: p.ID, Enabled: true}, key+"-enable")
	p = r.pluginInstallation(p.ID)
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: role, InstallationID: p.ID, Contribution: id}, key+"-select")
	return p
}

func installWorkflowAuthors(t *testing.T, r *poMCPRuntime, name, role, id string) (*protocol.PluginInstallation, func() *protocol.PluginInstallation) {
	t.Helper()
	install := func(source, key string) *protocol.PluginInstallation {
		return activateWorkflow(r, source, key, role, id)
	}
	source := filepath.Join(firstPartyPackages, name)
	first := install(source, name+"-a")
	return first, func() *protocol.PluginInstallation {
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
	ctx := protocolLifecycleContext(t.Context())
	var unbound extension.ContributionSource
	t.Run("plan", func(t *testing.T) {
		first, chooseSecond := installWorkflowAuthors(t, r, "plans", planworkflow.Reference, "plan-workflow")
		proposal := planworkflow.Proposal{Steps: []planworkflow.Step{{Description: "check originally proposed steps", Status: planworkflow.PlanStatusPending}}}
		issued, err := calls.AuthorPlan(ctx, unbound, proposal)
		if err != nil || issued.Source.InstallationID != first.ID {
			t.Fatalf("first author=%v, %v", issued.Source, err)
		}
		second := chooseSecond()
		if _, err := calls.ReviewPlan(ctx, issued.Source, issued.Document); err != nil {
			t.Fatalf("selection change withdrew the still-admitted original: %v", err)
		}
		r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: first.ID, Enabled: false}, "withdraw-original-plan")
		if _, err := calls.ReviewPlan(ctx, issued.Source, issued.Document); !errors.Is(err, plugin.ErrUnavailable) {
			t.Fatalf("replacement reviewed original: %v", err)
		}
		newDocument, err := calls.AuthorPlan(ctx, unbound, proposal)
		if err != nil || newDocument.Source.InstallationID != second.ID {
			t.Fatalf("new plan attributed to %v, %v", newDocument.Source, err)
		}
	})
	t.Run("goal", func(t *testing.T) {
		first, chooseSecond := installWorkflowAuthors(t, r, "goals", goalworkflow.Reference, "goal-workflow")
		create := goalworkflow.Request{Signal: goalworkflow.Start, Objective: "capture the original owner"}
		issued, err := calls.DecideGoal(ctx, unbound, create)
		if err != nil || issued.Next == nil || issued.Source.InstallationID != first.ID {
			t.Fatalf("first author=%v, %v", issued.Source, err)
		}
		next := goalworkflow.Request{Signal: goalworkflow.NextRun, Current: issued.Next, Ordinal: 1}
		second := chooseSecond()
		round, err := calls.DecideGoal(ctx, issued.Source, next)
		if err != nil || round.Source != issued.Source || round.Instructions == "" {
			t.Fatalf("existing goal used %v, %v", round.Source, err)
		}
		r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: first.ID, Enabled: false}, "withdraw-original-goal")
		if _, err := calls.DecideGoal(ctx, issued.Source, next); !errors.Is(err, plugin.ErrUnavailable) {
			t.Fatalf("replacement advanced original goal: %v", err)
		}
		session, err := r.api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: t.TempDir()}})
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		original, err := (goal.Snapshot{SessionID: testsupport.MustSessionID(session.ID), CreatedAt: now}).Publish(*issued.Next, issued.Source, testsupport.MustIncarnation("original-goal"), now)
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
			SegmentID:         testsupport.MustSegmentID("seg_original_receipt"),
			ModelSelection:    testsupport.MustModelSelection("anthropic", "claude-test"),
			GoalIncarnationID: original.IncarnationID(), CreatedAt: now,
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
		created, err := calls.DecideGoal(ctx, unbound, create)
		if err != nil || created.Source.InstallationID != second.ID {
			t.Fatalf("new goal attributed to %v, %v", created.Source, err)
		}
		r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: first.ID, Enabled: true}, "restore-original-goal")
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
		settled, err := calls.DecideGoal(ctx, issued.Source, terminal)
		if err != nil || settled.Source != issued.Source || settled.Next == nil || settled.Next.Reason != goalworkflow.GoalReasonRunNotCompleted {
			t.Fatalf("original author did not resume its receipt: %+v %v", settled, err)
		}
		for _, invalid := range []goalworkflow.Request{
			{Signal: goalworkflow.TerminalRun, Current: issued.Next},
			{Signal: goalworkflow.Pause, Current: issued.Next, Reason: goalworkflow.GoalReasonRunNotCompleted},
		} {
			d, err := calls.DecideGoal(ctx, issued.Source, invalid)
			if err != nil || d.Refusal != goalworkflow.Invalid || d.Next != nil {
				t.Errorf("%s without supporting evidence produced %+v (%v)", invalid.Signal, d.Decision, err)
			}
		}

	})
}
