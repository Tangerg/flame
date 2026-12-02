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
	"time"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"

	framehost "github.com/Tangerg/frame/host"
	"github.com/Tangerg/frame/process/runner"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

const scheduleCrashKey = "schedule-crash-start"

func scheduleCrashModel(t *testing.T, home string) chat.Model {
	return delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		const name = "schedules_create_schedule"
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
		call := chat.ToolCall{ID: "discover", Name: "search_tools", Arguments: `{"query":"select:schedules_create_schedule"}`}
		for _, definition := range request.Tools {
			if definition.Name == name {
				call = chat.ToolCall{ID: "original_create", Name: name, Arguments: `{"title":"original title","instructions":"inspect the original progress","cron":"0 0 1 1 *"}`}
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})}
}

func TestScheduleRecoveryCrashHelper(t *testing.T) {
	phase := testsupport.ScheduleCrashPhase(os.Getenv("FLAME_TEST_SCHEDULE_CRASH"))
	if phase == "" {
		return
	}
	home := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}

	if phase == testsupport.ScheduleCrashResolution {
		parkAfterScheduleResolution(stores)
	}

	cfg := scheduleCrashConfig(t, stores, home)
	if phase == testsupport.ScheduleCrashDisable {
		disableOriginalScheduleBinding(t, cfg)
		return
	}
	host, api := buildProtocolRuntime(t, cfg, home)
	defer host.Close()
	if phase == testsupport.ScheduleCrashCommit || phase == testsupport.ScheduleCrashEdited {
		startOriginalScheduleCreate(t, host, api, home, phase)
		t.Fatal("original result was not withheld")
	}
	receipt, err := stores.CommandAcceptances.Lookup(t.Context(), scheduleCrashKey)
	acceptance, recorded := receipt.Accepted()
	if err != nil || !recorded {
		t.Fatalf("original receipt: %+v,%v", receipt, err)
	}
	current, found, err := stores.Runs.Run(t.Context(), acceptance.RunID)
	if err != nil || !found {
		t.Fatalf("original Run is missing: %v", err)
	}
	segmentID := acceptance.SegmentID
	if active := current.ActiveSegmentID(); !active.IsZero() {
		segmentID = active
	}
	_, events, err := api.SubscribeRun(acceptedCrashContext(t), protocol.SubscribeRunRequest{RunID: acceptance.RunID.String(), SegmentID: segmentID.String(), Snapshot: &protocol.ItemReadWindow{}})
	if err != nil && !errors.Is(err, protocol.ErrRunFinished) {
		t.Fatal(err)
	}
	if err == nil {
		for _, err := range events {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	value, err := api.GetRun(acceptedCrashContext(t), protocol.GetRunRequest{RunID: acceptance.RunID.String()})
	want := protocol.OutcomeCompleted
	if phase.Inconclusive() {
		want = protocol.OutcomeLost
	}
	if err != nil || value.Outcome == nil || value.Outcome.Type != want {
		lookup, _ := os.ReadFile(os.Getenv("FLAME_TEST_SCHEDULE_EVIDENCE") + "." + string(testsupport.ScheduleCrashFinish))
		outcome, _ := json.Marshal(value.Outcome)
		t.Fatalf("recovered Run: %+v, outcome=%s, error=%v, lookup=%s", value, outcome, err, lookup)
	}
}

func disableOriginalScheduleBinding(t *testing.T, cfg assemblyConfig) {
	t.Helper()
	lifetime := newRuntimeLifetime(t.Context(), cfg.resources)
	defer func() {
		if err := lifetime.close(); err != nil {
			t.Error(err)
		}
	}()
	packages, err := buildPluginPackages(cfg, lifetime)
	if err != nil {
		t.Fatal(err)
	}
	callbacks := pluginmcp.NewCallbacks()
	defer func() {
		if err := callbacks.Close(); err != nil {
			t.Error(err)
		}
	}()
	framework, err := buildFramework(t.Context(), cfg, lifetime, packages, callbacks)
	if err != nil {
		t.Fatal(err)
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
		if err := framework.host.Disable(t.Context(), dependency.InstallationID.Host()); err != nil {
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
		if invocation, ok := testsupport.ToolInvocationOf(item); ok && invocation.Name == "schedules_create_schedule" && item.Status() == transcript.ItemCompleted {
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
	cfg := protocolRuntimeConfig(t, stores, scheduleCrashModel(t, home))
	processRunner, err := runner.NewDaemon(runner.DaemonConfig{
		Executable: cfg.deployment.RunnerExecutable(), Directory: filepath.Join(home, "runner"), StartTimeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.processRunner = processRunner
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := processRunner.Close(ctx); err != nil {
			t.Error(err)
		}
	})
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
func startOriginalScheduleCreate(t *testing.T, host *Instance, api *delivery.Handler, home string, phase testsupport.ScheduleCrashPhase) {
	t.Helper()
	endpoint := host.Endpoint()
	r := &poMCPRuntime{t: t, host: host, api: api, endpoint: endpoint}
	installed := poMCPActivate(r, os.Getenv("FLAME_TEST_SCHEDULE_SOURCE"))
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(server, scheduleToolsReady)
	session, err := api.CreateSession(t.Context(), protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}})
	if err != nil {
		t.Fatal(err)
	}
	options := acceptedCommandOptions()
	options.IdempotencyKey = scheduleCrashKey
	started := endpoint.Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Create the recurring original progress inspection."}}}, options)
	if started.Failure != nil {
		t.Fatal(started.Failure)
	}
	for _, err := range started.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	if phase == testsupport.ScheduleCrashEdited {
		runID := started.Value.(*protocol.StartRunResponse).RunID
		pending, err := api.ListInterrupts(acceptedCrashContext(t), protocol.ListInterruptsRequest{RootRunID: runID})
		if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
			t.Fatalf("approval: %+v,%v", pending, err)
		}
		request := protocol.ResumeRunRequest{RunID: runID, Responses: []protocol.InterruptResponse{{ItemID: pending.Data[0].Interrupts[0].ItemID, Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalApprove, EditedArgs: map[string]any{"title": "edited title", "instructions": "inspect the original progress", "cron": "0 0 1 1 *"}}}}}
		options := acceptedCommandOptions()
		options.IdempotencyKey = "edited-resume"
		resumed := endpoint.Invoke(t.Context(), delivery.RunsResume, request, options)
		if resumed.Failure != nil {
			t.Fatal(resumed.Failure)
		}
		for _, err := range resumed.Events {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}
