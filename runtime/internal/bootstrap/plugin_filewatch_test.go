package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestFilewatchInstalledIngressReconcilesLostOpeningAcrossDisableAndRestart(t *testing.T) {
	t.Run("new-work", func(t *testing.T) { testFilewatchRetry(t, false) })
	t.Run("continue-work", func(t *testing.T) { testFilewatchRetry(t, true) })
}

func testFilewatchRetry(t *testing.T, follow bool) {
	t.Helper()
	cfg := testRuntimeConfig(t)
	var calls atomic.Int32
	var input atomic.Value
	input.Store("")
	firstModelCall := make(chan struct{})
	releaseFirst := make(chan struct{})
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		first := calls.Add(1) == 1
		encoded, err := json.Marshal(request.Messages)
		if err != nil {
			t.Error(err)
		}
		input.Store(string(encoded))
		if follow && first {
			close(firstModelCall)
			select {
			case <-releaseFirst:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return completedTextResponse("observed source inspected"), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	fault := newLostOpeningFault()
	r := poMCPOpenWithHostFault(t, cfg, fault.wrap)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "filewatch"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	contracts, err := plugincontract.ParseCapability([]byte(testsupport.FilewatchCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	call := func(method string, value any, key string) string {
		t.Helper()
		encoded, err := framevalue.EncodeJSON(value)
		if err != nil {
			t.Fatal(err)
		}
		result := r.must(delivery.PluginsCall, protocol.CallPluginRequest{
			Route: protocol.PluginCallRoute{
				InstallationID: installed.ID,
				Digest:         installed.Selected.Digest,
				Contribution:   "filewatch-operations",
				Contract:       contracts.Identity().String(),
				Method:         method,
				Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
			},
			Input: encoded.String(),
		}, key).(*protocol.CallPluginResponse)
		if result.Failure != nil {
			t.Fatalf("filewatch operation failed: %+v", result.Failure)
		}
		return result.Output
	}
	wait := func(check func() bool) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for !check() {
			select {
			case <-deadline:
				t.Fatal("installed filewatch state did not arrive")
			case <-time.After(25 * time.Millisecond):
			}
		}
	}
	status := func(phase testsupport.FilewatchStatusV1OutputPhase, revision int64) bool {
		var value testsupport.FilewatchStatusV1Output
		if err := json.Unmarshal([]byte(call(testsupport.FilewatchStatusV1Method, struct{}{}, "")), &value); err != nil {
			t.Fatal(err)
		}
		if value.Phase == testsupport.FilewatchStatusV1OutputPhaseFailed {
			t.Fatalf("published source failed: %+v", value)
		}
		return value.Phase == phase && generatedInteger(t, value.Revision) == uint64(revision)
	}
	events := func() testsupport.FilewatchEventsV1Output {
		var value testsupport.FilewatchEventsV1Output
		if err := json.Unmarshal([]byte(call(testsupport.FilewatchEventsV1Method, struct{}{}, "")), &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	capture := func(id string) testsupport.FilewatchEventV1Output {
		var value testsupport.FilewatchEventV1Output
		if err := json.Unmarshal([]byte(call(testsupport.FilewatchEventV1Method, testsupport.FilewatchEventV1Input{Id: id}, "")), &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	workspace := r.must(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Ref: &protocol.WorkspaceRef{Path: cfg.defaultWorkspacePath}}, "").(*protocol.WorkspaceInfo)
	const watchedName = " source.txt"
	path := filepath.Join(workspace.Ref.Path, watchedName)
	if err := os.WriteFile(path, []byte("initial baseline"), 0600); err != nil {
		t.Fatal(err)
	}
	draft := testsupport.FilewatchConfigureV1InputDraft{}
	draft.Title, draft.Workspace, draft.Paths = strings.Repeat("📂", 200), workspace.Ref.Path, []string{watchedName}
	draft.Instructions = "Inspect the original observed source."
	var existing *protocol.Session
	if follow {
		existing = r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Original analysis", Workspace: &workspace.Ref}, "original-work").(*protocol.Session)
		draft.TargetSessionId = &existing.ID
	} else {
		draft.Provider, draft.Model = new(cfg.defaultSelection.Provider()), new(cfg.defaultSelection.Model())
	}
	configured := call(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{ExpectedRevision: generatedNumber(t, "1"), Trigger: &draft}, "configure-source")
	wait(func() bool { return status(testsupport.FilewatchStatusV1OutputPhaseWatching, 2) })
	changed := managedServiceChange(t, r, protocol.TopicPluginDataChanged)
	if err := os.WriteFile(path, []byte("external source edit"), 0600); err != nil {
		t.Fatal(err)
	}
	var accepted protocol.StartRunResponse
	select {
	case accepted = <-fault.opening:
	case <-time.After(10 * time.Second):
		t.Fatal("external file edit did not reach canonical Run admission")
	}
	requireManagedServiceChange(t, changed)
	var original *testsupport.FilewatchCapture
	wait(func() bool {
		values := events()
		if len(values) != 1 {
			return false
		}
		if values[0].Accepted {
			t.Fatal("lost opening invented private acceptance")
		}
		pending := capture(values[0].Id)
		if pending.Accepted || pending.AdmittedRunId != nil {
			t.Fatal("pending detail invented an admitted Run")
		}
		original = pending.Capture
		return true
	})
	plannedRun := accepted.RunID
	if original.Trigger.Title != draft.Title {
		t.Fatalf("captured title differs from the configured title: %q", original.Trigger.Title)
	}
	if follow {
		plannedRun = ""
		if original.SessionId != existing.ID {
			t.Fatal("continued source went to another Session")
		}
	}
	if original.RunId != plannedRun || original.Invocation.Origin != string(extension.Automatic) || original.Invocation.Target.Reference != installed.ID || original.Kind != "changed" {
		t.Fatalf("capture differs from canonical opening: %+v %+v", original, accepted)
	}
	if follow {
		select {
		case <-firstModelCall:
		case <-time.After(10 * time.Second):
			t.Fatal("continued Run did not reach the model")
		}
	}
	call(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{ExpectedRevision: generatedNumber(t, "2"), Trigger: nil}, "disable-source")
	wait(func() bool { return status(testsupport.FilewatchStatusV1OutputPhaseDisabled, 3) })
	if follow {
		run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: accepted.RunID}, "").(*protocol.RunRef)
		if run.Outcome != nil || calls.Load() != 1 {
			t.Fatalf("disabling observation ended active work: %+v calls=%d", run.Outcome, calls.Load())
		}
		close(releaseFirst)
	}
	wait(func() bool {
		run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: accepted.RunID}, "").(*protocol.RunRef)
		if run.SessionID != original.SessionId {
			t.Fatal("canonical Run belongs to another captured Session")
		}
		return run.Outcome != nil && run.Outcome.Type == runoutcome.Completed
	})
	modelInput := input.Load().(string)
	if calls.Load() != 1 || !strings.Contains(modelInput, draft.Instructions) || !strings.Contains(modelInput, watchedName) ||
		!strings.Contains(modelInput, `\"revision\":2`) || strings.Contains(modelInput, "external source edit") {
		t.Fatal("the Run must receive the original rule and observed paths without file contents")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	wait(func() bool { values := events(); return len(values) == 1 && values[0].Accepted })
	values := events()
	settled := capture(values[0].Id)
	if !settled.Accepted || settled.AdmittedRunId == nil || *settled.AdmittedRunId != accepted.RunID {
		t.Fatalf("accepted detail did not expose its admitted Run %q", accepted.RunID)
	}
	if !reflect.DeepEqual(settled.Capture, original) || values[0].RunId != accepted.RunID || calls.Load() != 1 {
		t.Fatalf("recovery changed intent or reexecuted the accepted Run: %+v calls=%d", values, calls.Load())
	}
	if follow {
		recovered := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: existing.ID}, "").(*protocol.Session)
		if recovered.Provider != existing.Provider || recovered.Model != existing.Model {
			t.Fatal("continuation changed the Session default")
		}
	}
	if replay := call(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{ExpectedRevision: generatedNumber(t, "1"), Trigger: &draft}, "configure-source"); replay != configured {
		t.Fatal("configure replay replaced the disabled rule")
	}
	wait(func() bool { return status(testsupport.FilewatchStatusV1OutputPhaseDisabled, 3) })
	var disabled testsupport.FilewatchGetV1Output
	if err := json.Unmarshal([]byte(call(testsupport.FilewatchGetV1Method, struct{}{}, "")), &disabled); err != nil || generatedInteger(t, disabled.Revision) != 3 || disabled.Trigger != nil {
		t.Fatalf("disabled rule changed after receipt replay: %+v %v", disabled, err)
	}
	draft.Instructions = "Inspect the second observed source."
	call(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{ExpectedRevision: generatedNumber(t, "3"), Trigger: &draft}, "rearm-source")
	wait(func() bool { return status(testsupport.FilewatchStatusV1OutputPhaseWatching, 4) })
	if err := os.WriteFile(path, []byte("second external source edit"), 0600); err != nil {
		t.Fatal(err)
	}
	wait(func() bool {
		values := events()
		if len(values) != 2 || !values[0].Accepted || values[0].RunId == accepted.RunID || follow && values[0].SessionId != original.SessionId {
			return false
		}
		run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: values[0].RunId}, "").(*protocol.RunRef)
		return run.Outcome != nil && run.Outcome.Type == runoutcome.Completed
	})
	if calls.Load() != 2 {
		t.Fatalf("rearmed observation executed %d total model calls, want 2", calls.Load())
	}
}
