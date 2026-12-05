package bootstrap

import (
	"errors"
	"testing"
	"time"

	questioncontract "github.com/Tangerg/flame/packages/go-sdk/question"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"

	"github.com/Tangerg/scope/core/chatclient"
)

func runtimeConfigWithRequiredDeps(t *testing.T) assemblyConfig {
	t.Helper()

	client, err := chatclient.New(newReplyStub("ok"))
	if err != nil {
		t.Fatalf("chat client: %v", err)
	}

	workspace := t.TempDir()
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: testsupport.TempDirectory(t), ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stores.Close() })
	deployment := testsupport.CurrentDistribution(t)
	return assemblyConfig{
		distribution:     testDistributionPreset(t),
		deployment:       deployment,
		processRunner:    testsupport.NewProcessRunner(t, deployment, testsupport.TempDirectory(t)),
		stores:           stores,
		defaultSelection: testsupport.MustModelSelection("anthropic", "claude-test"),
		approvalMode:     approval.ModeSafe,
		userHome:         t.TempDir(), defaultWorkspacePath: workspace,
		skillsUserDir:    t.TempDir(),
		modelProviders:   testChatResolver(client),
		buildID:          "sha256:0000000000000000000000000000000000000000000000000000000000000000",
		providerRegistry: stores.Providers,
	}
}

func TestAssemblyRecoversParkedRunWithIncompatibleDeployment(t *testing.T) {
	cfg := runtimeConfigWithRequiredDeps(t)
	ctx := t.Context()
	const (
		runID     = "run_park"
		sessionID = "ses_park"
		memberID  = "member_park"
	)
	createdAt := time.Date(2026, 7, 16, 1, 0, 0, 0, time.UTC)
	parkedAt := createdAt.Add(time.Second)
	owner := testsupport.Must(session.New(session.Draft{
		ID: testsupport.MustSessionID(sessionID), Workspace: testsupport.Must(session.NewWorkspace(t.TempDir())),
		Selection: cfg.defaultSelection, CreatedAt: createdAt,
	}))
	if err := cfg.stores.Sessions.Insert(ctx, owner); err != nil {
		t.Fatalf("insert Session: %v", err)
	}
	draft := run.Draft{
		RunID: testsupport.MustRunID(runID), SessionID: owner.ID(), SegmentID: testsupport.MustSegmentID("seg_open"),
		Capabilities:   run.Capabilities{InterruptTypes: []run.InterruptType{run.InterruptQuestion}},
		ModelSelection: owner.Selection(), CreatedAt: createdAt,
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
		transcript.Question{Fields: []transcript.QuestionField{{Prompt: "Continue?", Kind: questioncontract.Text}}},
	))
	if err := cfg.stores.Transcript.AppendItem(ctx, question); err != nil {
		t.Fatalf("put transcript item: %v", err)
	}
	if err := cfg.stores.Interrupts.Open(ctx, bootstrapPending(
		runID,
		sessionID,
		memberID,
		"item_park",
		createdAt,
		parkedAt,
		parkedAt,
	)); err != nil {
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
