package bootstrap

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/question"
)

func testRuntimeConfig(t *testing.T) assemblyConfig {
	t.Helper()
	return testRuntimeConfigAt(t, disttest.TempDirectory(t), disttest.TempDirectory(t))
}

func testRuntimeConfigAt(t *testing.T, dataDirectory, runnerDirectory string) assemblyConfig {
	t.Helper()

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
		modelProviders: scriptedProviders{model: newReplyStub("ok")},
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
	asked := testsupport.Must(transcript.NewQuestion(
		transcript.ItemIdentity{ItemID: testsupport.MustItemID("item_park"), RunID: active.ID(), SessionID: owner.ID(), OccurredAt: parkedAt},
		transcript.Question{Fields: []question.Field{{Prompt: "Continue?", Kind: question.Text}}},
	))
	if err := cfg.stores.Transcript.AppendItem(ctx, asked); err != nil {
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

	if _, found, err := cfg.stores.Interrupts.Get(ctx, draft.RunID); err != nil || found {
		t.Fatalf("pending after assemble = %t, %v, want none", found, err)
	}
	if _, err := cfg.stores.ExecutorCheckpoints.LoadCheckpoint(ctx, memberID); !errors.Is(err, runs.ErrExecutorCheckpointNotFound) {
		t.Fatalf("executor checkpoint after assemble = %v, want not found", err)
	}
	listed, err := cfg.stores.Runs.ListRuns(ctx, testsupport.MustSessionID(sessionID))
	lost := false
	if len(listed) == 1 {
		_, lost = listed[0].Loss()
	}
	if err != nil || len(listed) != 1 || !lost {
		t.Fatalf("runs after assemble = (%+v, %v), want run_lost", listed, err)
	}
}
