//go:build darwin || linux

package bootstrap

import (
	"context"
	"crypto/sha256"
	json "encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	framehost "github.com/Tangerg/frame/runtime/host"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

const scheduleCrashKey = "test-command-schedule-crash-start"

func scheduleCrashModel(t *testing.T, home string) chat.Model {
	return delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		const name = "schedules_create"
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult != nil && part.ToolResult.Name == name {
					result, err := json.Marshal(part.ToolResult.Output.Details)
					if err != nil {
						return nil, err
					}
					if err := os.WriteFile(filepath.Join(home, "recovered-model-result.json"), result, 0600); err != nil {
						return nil, err
					}
					completion := completedTextResponse("scheduled from the original result")
					completion.Metadata = &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}}
					return completion, nil
				}
			}
		}
		call := loadToolsCall("discover", "schedules_create")
		for _, definition := range request.Tools {
			if definition.Name == name {
				call = chat.ToolCall{ID: "original_create", Name: name, Arguments: `{"title":"original title","instructions":"inspect the original progress","cron":"0 0 1 1 *"}`}
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})}
}

func TestScheduleRecoveryCrashHelper(t *testing.T) {
	phase := testsupport.ScheduleCrashPhase(os.Getenv("FLAME_TEST_SCHEDULE_CRASH"))
	if phase == "" {
		return
	}
	home := os.Getenv("FLAME_HOME")
	stores := openProtocolStores(t)

	if phase == testsupport.ScheduleCrashResolution {
		parkAfterScheduleResolution(stores)
	}

	cfg := scheduleCrashConfig(t, stores, home)
	if phase == testsupport.ScheduleCrashDisable {
		disableOriginalScheduleBinding(t, cfg)
		return
	}
	host, api := buildProtocolRuntime(t, cfg, home)
	if phase == testsupport.ScheduleCrashCommit || phase == testsupport.ScheduleCrashEdited {
		startOriginalScheduleCreate(t, host, api, home, phase)
		t.Fatal("original result was not withheld")
	}
	receipt, err := stores.CommandAcceptances.Lookup(t.Context(), scheduleCrashKey)
	acceptance, recorded := receipt.Accepted()
	if err != nil || !recorded {
		t.Fatalf("original receipt: %+v,%v", receipt, err)
	}
	waitForProtocolRunTerminal(t, acceptedCrashContext(t), api, acceptance.RunID.String())
	value, err := api.query[*protocol.RunDetail](acceptedCrashContext(t), "runs.get", getRunRequest(t, api, acceptance.RunID.String()))
	want := runoutcome.Completed
	if phase.Inconclusive() {
		want = runoutcome.Lost
	}
	if err != nil || value.Run.Outcome == nil || value.Run.Outcome.Kind != want {
		lookup, _ := os.ReadFile(os.Getenv("FLAME_TEST_SCHEDULE_EVIDENCE") + "." + string(testsupport.ScheduleCrashFinish))
		outcome, _ := json.Marshal(value.Run.Outcome)
		t.Fatalf("recovered Run: %+v, outcome=%s, error=%v, lookup=%s", value, outcome, err, lookup)
	}
}

func disableOriginalScheduleBinding(t *testing.T, cfg assemblyConfig) {
	t.Helper()
	lifetime := newRuntimeLifetime(t.Context(), cfg.resources)
	defer func() {
		if err := lifetime.awaitShutdown(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	packages, err := buildPluginPackages(cfg, lifetime, func(invalidation.Notice) {})
	if err != nil {
		t.Fatal(err)
	}
	framework, err := buildFramework(t.Context(), cfg, lifetime, packages, func(invalidation.Notice) {})
	if err != nil {
		t.Fatal(err)
	}
	// This crash cut opens Frame without assembling the Run executor. Complete
	// ownership recovery before withdrawing the original binding.
	if err := framework.recovery.restore(t.Context()); err != nil {
		t.Fatalf("recover original execution ownership: %v", err)
	}
	if err := cfg.stores.Admission.RecoveryError(); err != nil {
		t.Fatalf("original execution ownership did not recover: %v", err)
	}
	receipt, err := cfg.stores.CommandAcceptances.Lookup(t.Context(), scheduleCrashKey)
	acceptance, recorded := receipt.Accepted()
	if err != nil || !recorded {
		t.Fatalf("original accepted command: %t, %v", recorded, err)
	}
	root := (scoperun.StartID{Scope: acceptance.SessionID.String(), Key: acceptance.RunID.String()}).Root()
	checkpoint, err := cfg.stores.ExecutorCheckpoints.LoadCheckpoint(t.Context(), root.String())
	if err != nil {
		t.Fatalf("original retained execution: %v", err)
	}
	dependencies := checkpoint.Dependencies()
	if len(dependencies) == 0 {
		t.Fatal("original execution has no retained installation")
	}
	for _, dependency := range dependencies {
		snapshot, found, err := cfg.stores.Installations.Get(t.Context(), dependency.InstallationID)
		if err != nil || !found {
			t.Fatalf("recover retained installation %v: %t, %v", dependency.InstallationID, found, err)
		}
		if err := framework.host.Disable(t.Context(), dependency.InstallationID.Host(), plugins.InstallationIntent{ExpectedVersion: snapshot.Version}); err != nil {
			t.Fatal(err)
		}
	}
}

func scheduleResolutionCommitted(ctx context.Context, stores *persistence.Bundle) (bool, error) {
	receipt, err := stores.CommandAcceptances.Lookup(ctx, scheduleCrashKey)
	acceptance, recorded := receipt.Accepted()
	if err != nil || !recorded {
		return false, err
	}
	items, err := stores.Transcript.List(ctx, acceptance.SessionID)
	if err != nil {
		return false, err
	}
	for _, item := range items {
		if call, ok := item.ToolCall(); ok && call.Invocation.Name == "schedules_create" && item.Status() == transcript.ItemCompleted {
			return true, nil
		}
	}
	return false, nil
}

func scheduleCrashReady(evidence string) error {
	ready, err := os.OpenFile(evidence+".ready", os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = ready.WriteString("ready\n")
	return errors.Join(err, ready.Close())
}

// parkAfterScheduleResolution parks the Runtime right after Scope commits the
// original create's resolution, so the parent can SIGKILL it there.
func parkAfterScheduleResolution(stores *persistence.Bundle) {
	commit := stores.CommitPluginReferences
	stores.CommitPluginReferences = func(ctx context.Context, host framehost.Host, identity string, checkpoint runs.ExecutorCheckpoint, apply func(context.Context) error) error {
		if err := commit(ctx, host, identity, checkpoint, apply); err != nil {
			return err
		}
		settled, err := scheduleResolutionCommitted(ctx, stores)
		if err != nil || !settled {
			return err
		}
		if err := scheduleCrashReady(os.Getenv("FLAME_TEST_SCHEDULE_EVIDENCE")); err != nil {
			return err
		}
		<-ctx.Done()
		return context.Cause(ctx)
	}
}

// scheduleCrashConfig assembles the helper Runtime with its own runner and the
// build identity of this test binary, so every re-executed helper is one build.
func scheduleCrashConfig(t *testing.T, stores *persistence.Bundle, home string) assemblyConfig {
	t.Helper()
	runner := testsupport.NewProcessRunner(t, testsupport.CurrentDistribution(t), filepath.Join(home, "runner"))
	cfg := protocolRuntimeConfigWithRunner(t, stores, scheduleCrashModel(t, home), runner)
	cfg.approvalMode = approval.ModeYolo
	if os.Getenv("FLAME_TEST_SCHEDULE_EDITED") == "1" {
		cfg.approvalMode = approval.ModeSafe
	}
	executable, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.New()
	_, err = io.Copy(hash, executable)
	if err := errors.Join(err, executable.Close()); err != nil {
		t.Fatal(err)
	}
	var sum [sha256.Size]byte
	copy(sum[:], hash.Sum(nil))
	cfg.buildID = runs.BuildFromSHA256(sum).String()
	return cfg
}

// startOriginalScheduleCreate installs the schedules package and starts the Run
// whose create the probe cuts; an edited phase approves it with edited arguments.
func startOriginalScheduleCreate(t *testing.T, host *Instance, api *protocolFixture, home string, phase testsupport.ScheduleCrashPhase) {
	t.Helper()
	endpoint := host.Endpoint()
	r := &poMCPRuntime{t: t, Instance: host, api: api}
	installed := poMCPActivate(r, os.Getenv("FLAME_TEST_SCHEDULE_SOURCE"))
	server := new(installedServerKey(installed.ID, "schedules"))
	r.poMCPTools(server, scheduleToolsReady)
	session, err := api.command[*protocol.SessionInfo](t.Context(), "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	options := runCommandOptions(endpoint, scheduleCrashKey)
	openingChanges := observeBefore(t, t.Context(), api, session.ID)
	started := endpoint.Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Create the recurring original progress inspection."}}}, options)
	if started.Failure != nil {
		t.Fatal(started.Failure)
	}
	openingChanges.rootID = started.Value.(*protocol.Started).RunID
	awaitBoundary(t, openingChanges, "original opening")
	if phase == testsupport.ScheduleCrashEdited {
		runID := started.Value.(*protocol.Started).RunID
		pending, err := api.query[*protocol.Page[protocol.Request]](acceptedCrashContext(t), "requests.list", protocol.ListRequestsRequest{RootRunID: runID})
		if err != nil || len(pending.Data) != 1 {
			t.Fatalf("approval: %+v,%v", pending, err)
		}
		preview, err := api.query[*protocol.ApprovalPreview](acceptedCrashContext(t), "requests.preview", previewApprovalRequest(t, pending.Data[0], protocol.DecisionAllow, map[string]any{"title": "edited title", "instructions": "inspect the original progress", "cron": "0 0 1 1 *"}, false))
		if err != nil {
			t.Fatal(err)
		}
		request := decision(pending.Data[0], protocol.DecisionAllow)
		request.Answers[0].Preview = &preview.Preview
		options := runCommandOptions(endpoint, fixtureCommandKey("edited-resume"))
		resumed := endpoint.Invoke(t.Context(), delivery.RunsRespond, request, options)
		if resumed.Failure != nil {
			t.Fatal(resumed.Failure)
		}
		waitForProtocolRunTerminal(t, acceptedCrashContext(t), api, runID)
	}
}
