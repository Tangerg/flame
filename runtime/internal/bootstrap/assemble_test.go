package bootstrap

import (
	"errors"
	"fmt"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"os"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/identity"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"

	"github.com/Tangerg/scope/core/chatclient"
)

func testRuntimeConfig(t *testing.T) assemblyConfig {
	t.Helper()
	return testRuntimeConfigAt(t, disttest.TempDirectory(t), disttest.TempDirectory(t))
}

func testRuntimeConfigAt(t *testing.T, dataDirectory, runnerDirectory string) assemblyConfig {
	t.Helper()

	client, err := chatclient.New(newReplyStub("ok"))
	if err != nil {
		t.Fatalf("chat client: %v", err)
	}

	workspace := t.TempDir()
	stores := openTestStores(t, dataDirectory)
	deployment := testsupport.CurrentDistribution(t)
	return assemblyConfig{
		distribution:     testDistributionPreset(t),
		deployment:       deployment,
		processRunner:    testsupport.NewProcessRunner(t, deployment, runnerDirectory),
		stores:           stores,
		defaultSelection: testsupport.MustModelSelection("anthropic", "claude-test"),
		approvalMode:     approval.ModeSafe,
		environment:      os.Environ(),
		userHome:         t.TempDir(), defaultWorkspacePath: workspace,
		skillsUserDir:  t.TempDir(),
		modelProviders: testChatResolver(client),
		buildID:        "sha256:0000000000000000000000000000000000000000000000000000000000000000",
	}
}

func openTestStores(t *testing.T, directory string) *persistence.Bundle {
	t.Helper()
	stores, err := persistence.Open(t.Context(), persistence.Config{
		DataDirectory: directory, ValidateDirectory: persistencefixture.UnleasedDirectory,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	})
	return stores
}

func reopenTestStores(t *testing.T, cfg *assemblyConfig) {
	t.Helper()
	if err := cfg.stores.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.stores = openTestStores(t, cfg.stores.DataDirectory)
}

func TestInterruptPagesKeepExactTimeAndBreakTiesByRoot(t *testing.T) {
	cfg := testRuntimeConfig(t)
	ctx := t.Context()
	base := time.Date(2026, 7, 16, 1, 0, 0, 0, time.UTC)
	delays := []time.Duration{time.Second, time.Millisecond, 0, time.Millisecond + time.Nanosecond, time.Millisecond}
	for i, delay := range delays {
		sessionID := testsupport.MustSessionID(fmt.Sprintf("ses_page_%d", i))
		owner := testsupport.Must(session.New(session.Draft{
			ID: sessionID, Workspace: testsupport.Must((workspaceadapter.Resolver{}).Bind(t.TempDir())),
			Selection: cfg.defaultSelection, CreatedAt: base,
		}))
		if err := cfg.stores.Sessions.Insert(ctx, owner); err != nil {
			t.Fatal(err)
		}
		id := fmt.Sprintf("run_page_%d", i)
		if err := cfg.stores.Runs.Admit(ctx, run.Draft{
			RunID: testsupport.MustRunID(id), SessionID: sessionID, SegmentID: testsupport.MustSegmentID("seg_page"),
			ModelSelection: owner.Defaults().Selection, CreatedAt: base,
		}); err != nil {
			t.Fatal(err)
		}
		if err := cfg.stores.Interrupts.Open(ctx, bootstrapPending(id, fmt.Sprintf("member_%d", i), fmt.Sprintf("item_%d", i), base.Add(delay))); err != nil {
			t.Fatal(err)
		}
	}
	var after *run.PageAnchor
	for _, i := range []int{2, 1, 4, 3, 0} {
		rows, err := cfg.stores.Interrupts.ListPage(ctx, identity.SessionID{}, identity.RunID{}, after, 1)
		if err != nil || len(rows) != 1 || rows[0].Root().RunID.String() != fmt.Sprintf("run_page_%d", i) || !rows[0].CreatedAt.Equal(base.Add(delays[i])) {
			t.Fatalf("page for index %d = %+v, %v", i, rows, err)
		}
		anchor := testsupport.Must(run.NewPageAnchor(rows[0].CreatedAt, rows[0].Root().RunID))
		after = &anchor
	}
	rows, err := cfg.stores.Interrupts.ListPage(ctx, identity.SessionID{}, identity.RunID{}, after, 1)
	if err != nil || len(rows) != 0 {
		t.Fatalf("final page = %+v, %v", rows, err)
	}
}

func TestAssemblyRecoversParkedRunWithIncompatibleDeployment(t *testing.T) {
	cfg := testRuntimeConfig(t)
	ctx := t.Context()
	const (
		runID     = "run_park"
		sessionID = "ses_park"
		memberID  = "member_park"
	)
	createdAt := time.Date(2026, 7, 16, 1, 0, 0, 0, time.UTC)
	parkedAt := createdAt.Add(time.Second)
	owner := testsupport.Must(session.New(session.Draft{
		ID: testsupport.MustSessionID(sessionID), Workspace: testsupport.Must((workspaceadapter.Resolver{}).Bind(t.TempDir())),
		Selection: cfg.defaultSelection, CreatedAt: createdAt,
	}))
	if err := cfg.stores.Sessions.Insert(ctx, owner); err != nil {
		t.Fatalf("insert Session: %v", err)
	}
	draft := run.Draft{
		RunID: testsupport.MustRunID(runID), SessionID: owner.ID(), SegmentID: testsupport.MustSegmentID("seg_open"),
		Capabilities:   run.Capabilities{InterruptTypes: []run.InterruptType{run.InterruptQuestion}},
		ModelSelection: owner.Defaults().Selection, CreatedAt: createdAt,
	}
	if err := cfg.stores.Runs.Admit(ctx, draft); err != nil {
		t.Fatalf("admit: %v", err)
	}
	active, found, err := cfg.stores.Runs.Run(ctx, draft.RunID)
	if err != nil || !found {
		t.Fatalf("read admitted Run: found=%t, err=%v", found, err)
	}
	parked := testsupport.Must(active.Suspend(parkedAt))
	if err := cfg.stores.Runs.Suspend(ctx, parked, active.ActiveSegmentID(), runs.CommitID{}); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	question := testsupport.Must(transcript.NewQuestion(
		transcript.ItemIdentity{ItemID: testsupport.MustItemID("item_park"), RunID: active.ID(), SessionID: owner.ID(), OccurredAt: parkedAt},
		transcript.Question{Fields: []questioncontract.Field{{Prompt: "Continue?", Kind: questioncontract.Text}}},
	))
	if err := cfg.stores.Transcript.AppendItem(ctx, question); err != nil {
		t.Fatalf("put transcript item: %v", err)
	}
	if err := cfg.stores.Interrupts.Open(ctx, bootstrapPending(runID, memberID, "item_park", parkedAt)); err != nil {
		t.Fatalf("open interrupt: %v", err)
	}
	if err := cfg.stores.ExecutorCheckpoints.SaveCheckpoint(ctx, bootstrapCheckpoint(memberID, sessionID)); err != nil {
		t.Fatalf("save executor checkpoint: %v", err)
	}

	host, err := assemble(ctx, cfg, newRuntimeLifetime(t.Context(), cfg.resources), buildToolEnvironment)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	t.Cleanup(func() { _ = host.Close() })

	if err := host.application.recoverUncertainExecutions(ctx); err != nil {
		t.Fatalf("recover uncertain executions: %v", err)
	}

	if pending, listErr := cfg.stores.Interrupts.List(ctx, testsupport.MustSessionID(sessionID)); listErr != nil || len(pending) != 0 {
		t.Fatalf("pending after assemble = (%+v, %v), want none", pending, listErr)
	}
	if _, loadCheckpointErr := cfg.stores.ExecutorCheckpoints.LoadCheckpoint(ctx, memberID); !errors.Is(loadCheckpointErr, runs.ErrExecutorCheckpointNotFound) {
		t.Fatalf("executor checkpoint after assemble = %v, want not found", loadCheckpointErr)
	}
	runs, err := cfg.stores.Runs.ListRuns(ctx, testsupport.MustSessionID(sessionID))
	lost := false
	if len(runs) == 1 {
		_, lost = runs[0].Loss()
	}
	if err != nil || len(runs) != 1 || !lost {
		t.Fatalf("runs after assemble = (%+v, %v), want run_lost", runs, err)
	}
}
