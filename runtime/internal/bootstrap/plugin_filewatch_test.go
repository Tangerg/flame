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
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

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
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	makeRequest := installedCapabilityRequests(t, installed, "filewatch-operations")
	wait := func(phase string, check func() bool) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for !check() {
			select {
			case <-deadline:
				t.Fatalf("installed filewatch did not %s (model calls: %d)", phase, calls.Load())
			case <-time.After(25 * time.Millisecond):
			}
		}
	}
	status := func(phase testsupport.FilewatchStatusV1OutputPhase, revision int64) bool {
		value := pluginOutput[testsupport.FilewatchStatusV1Output](r, makeRequest(testsupport.FilewatchStatusV1Method, struct{}{}), "")
		if value.Phase == testsupport.FilewatchStatusV1OutputPhaseFailed {
			t.Fatalf("published source failed: %+v", value)
		}
		return value.Phase == phase && generatedInteger(t, value.Revision) == uint64(revision)
	}
	events := func() testsupport.FilewatchEventsV1Output {
		return *pluginOutput[testsupport.FilewatchEventsV1Output](r, makeRequest(testsupport.FilewatchEventsV1Method, struct{}{}), "")
	}
	capture := func(id string) *testsupport.FilewatchEventV1Output {
		request := makeRequest(testsupport.FilewatchEventV1Method, testsupport.FilewatchEventV1Input{Id: id})
		return pluginOutput[testsupport.FilewatchEventV1Output](r, request, "")
	}
	workspace := r.must(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorDefault}}, "").(*protocol.Workspace)
	const watchedName = " source.txt"
	path := filepath.Join(workspace.Root.HostPath, watchedName)
	if err := os.WriteFile(path, []byte("initial baseline"), 0600); err != nil {
		t.Fatal(err)
	}
	draft := testsupport.FilewatchConfigureV1InputDraft{}
	draft.WorkspaceId = workspace.ID
	draft.Title, draft.Workspace, draft.Paths = strings.Repeat("📂", 200), workspace.Root.HostPath, []string{watchedName}
	draft.Instructions = "Inspect the original observed source."
	var existing *protocol.SessionInfo
	if follow {
		existing = r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Original analysis", WorkspaceID: workspace.ID}}, fixtureCommandKey("original-work")).(*protocol.SessionInfo)
		draft.TargetSessionId = &existing.ID
	} else {
		draft.Provider, draft.Model = new(cfg.defaultSelection.Provider()), new(cfg.defaultSelection.Model())
	}
	initial := makeRequest(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{ExpectedRevision: generatedNumber(t, "1"), Trigger: &draft})
	configured := r.mustPluginCall(initial, fixtureCommandKey("configure-source"))
	wait("activate revision 2", func() bool { return status(testsupport.FilewatchStatusV1OutputPhaseWatching, 2) })
	waitForChange := watchPluginData(r, installed.source("filewatch-operations"))
	if err := os.WriteFile(path, []byte("external source edit"), 0600); err != nil {
		t.Fatal(err)
	}
	var accepted protocol.Started
	select {
	case accepted = <-fault.opening:
	case <-time.After(10 * time.Second):
		t.Fatal("external file edit did not reach canonical Run admission")
	}
	waitForChange()
	var original *testsupport.FilewatchCapture
	wait("retain the unacknowledged opening", func() bool {
		values := events()
		if len(values) != 1 {
			return false
		}
		if values[0].Destination != nil {
			t.Fatal("lost opening invented private acceptance")
		}
		pending := capture(values[0].Id)
		if pending.Destination != nil {
			t.Fatal("pending detail invented an admitted Run")
		}
		original = pending.Capture
		return true
	})
	if original.Trigger.Title != draft.Title {
		t.Fatalf("captured title differs from the configured title: %q", original.Trigger.Title)
	}
	if follow {
		if original.Trigger.TargetSessionId == nil || *original.Trigger.TargetSessionId != existing.ID || accepted.SessionID != existing.ID {
			t.Fatal("continued source went to another Session")
		}
	}
	if accepted.SessionID == "" || accepted.RunID == "" || original.Invocation.Origin != string(extension.Automatic) || original.Invocation.Target.Reference != installed.ID || original.Kind != "changed" {
		t.Fatalf("capture differs from canonical opening: %+v %+v", original, accepted)
	}
	if follow {
		select {
		case <-firstModelCall:
		case <-time.After(10 * time.Second):
			t.Fatal("continued Run did not reach the model")
		}
	}
	r.mustPluginCall(makeRequest(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{ExpectedRevision: generatedNumber(t, "2"), Trigger: nil}), fixtureCommandKey("disable-source"))
	wait("disable revision 3", func() bool { return status(testsupport.FilewatchStatusV1OutputPhaseDisabled, 3) })
	if follow {
		run := r.must(delivery.RunsGet, getRunRequest(t, r.api, accepted.RunID), "").(*protocol.RunDetail).Run
		if run.Outcome != nil || calls.Load() != 1 {
			t.Fatalf("disabling observation ended active work: %+v calls=%d", run.Outcome, calls.Load())
		}
		close(releaseFirst)
	}
	wait("settle the initial run", func() bool {
		run := r.must(delivery.RunsGet, getRunRequest(t, r.api, accepted.RunID), "").(*protocol.RunDetail).Run
		if run.SessionID != accepted.SessionID {
			t.Fatal("canonical Run belongs to another captured Session")
		}
		return run.Outcome != nil && run.Outcome.Kind == runoutcome.Completed
	})
	modelInput := input.Load().(string)
	if calls.Load() != 1 || !strings.Contains(modelInput, draft.Instructions) || !strings.Contains(modelInput, watchedName) ||
		!strings.Contains(modelInput, `\"revision\":2`) || strings.Contains(modelInput, "external source edit") {
		t.Fatal("the Run must receive the original rule and observed paths without file contents")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	wait("recover the original destination after restart", func() bool { values := events(); return len(values) == 1 && values[0].Destination != nil })
	values := events()
	settled := capture(values[0].Id)
	if settled.Destination == nil || settled.Destination.RunId != accepted.RunID || settled.Destination.SessionId != accepted.SessionID {
		t.Fatalf("accepted detail did not expose its admitted Run %q", accepted.RunID)
	}
	if !reflect.DeepEqual(settled.Capture, original) || values[0].Destination.RunId != accepted.RunID || calls.Load() != 1 {
		t.Fatalf("recovery changed intent or reexecuted the accepted Run: %+v calls=%d", values, calls.Load())
	}
	if follow {
		recovered := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: existing.ID}, "").(*protocol.SessionInfo)
		if !reflect.DeepEqual(recovered.Defaults, existing.Defaults) {
			t.Fatal("continuation changed the Session default")
		}
	}
	if replay := r.mustPluginCall(initial, fixtureCommandKey("configure-source")); replay != configured {
		t.Fatal("configure replay replaced the disabled rule")
	}
	wait("replay the disabled rule", func() bool { return status(testsupport.FilewatchStatusV1OutputPhaseDisabled, 3) })
	disabled := pluginOutput[testsupport.FilewatchGetV1Output](r, makeRequest(testsupport.FilewatchGetV1Method, struct{}{}), "")
	if generatedInteger(t, disabled.Revision) != 3 || disabled.Trigger != nil {
		t.Fatalf("disabled rule changed after receipt replay: %+v", disabled)
	}
	draft.Instructions = "Inspect the second observed source."
	r.mustPluginCall(makeRequest(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{ExpectedRevision: generatedNumber(t, "3"), Trigger: &draft}), fixtureCommandKey("rearm-source"))
	wait("rearm revision 4", func() bool { return status(testsupport.FilewatchStatusV1OutputPhaseWatching, 4) })
	if err := os.WriteFile(path, []byte("second external source edit"), 0600); err != nil {
		t.Fatal(err)
	}
	wait("settle the rearmed run", func() bool {
		values := events()
		if len(values) != 2 || values[0].Destination == nil || values[0].Destination.RunId == accepted.RunID || follow && values[0].Destination.SessionId != accepted.SessionID {
			return false
		}
		run := r.must(delivery.RunsGet, getRunRequest(t, r.api, values[0].Destination.RunId), "").(*protocol.RunDetail).Run
		return run.Outcome != nil && run.Outcome.Kind == runoutcome.Completed
	})
	if calls.Load() != 2 {
		t.Fatalf("rearmed observation executed %d total model calls, want 2", calls.Load())
	}
}

// An observation whose Run can never start ends with the reason, and its rule
// goes on watching.
func TestFilewatchEndsAnObservationWhoseSessionIsGone(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "filewatch"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	operation := installedCapabilityRequests(t, installed, "filewatch-operations")
	changes := protocol.Topic{Name: protocol.TopicContribution, Source: new(installed.source("filewatch-operations"))}
	status := func(context.Context) (*testsupport.FilewatchStatusV1Output, error) {
		return pluginOutput[testsupport.FilewatchStatusV1Output](r, operation(testsupport.FilewatchStatusV1Method, struct{}{}), ""), nil
	}
	watching := func(current *testsupport.FilewatchStatusV1Output) bool {
		return current.Phase == testsupport.FilewatchStatusV1OutputPhaseWatching
	}

	workspace := r.must(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorDefault}}, "").(*protocol.Workspace)
	const watched = "source.txt"
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(workspace.Root.HostPath, watched), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("baseline")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Analysis", WorkspaceID: workspace.ID}}, fixtureCommandKey("analysis")).(*protocol.SessionInfo)
	r.mustPluginCall(operation(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{
		ExpectedRevision: generatedNumber(t, "1"),
		Trigger: &testsupport.FilewatchConfigureV1InputDraft{
			Title: "Continue the analysis", Instructions: "Inspect the change.", TargetSessionId: &session.ID,
			WorkspaceId: workspace.ID, Workspace: workspace.Root.HostPath, Paths: []string{watched},
		},
	}), fixtureCommandKey("watch-source"))
	awaitRuntimeState(t, t.Context(), r.api, changes, "the watch", status, watching)

	r.must(delivery.SessionsDelete, deletionRequest(t, r.api, session.ID), fixtureCommandKey("delete-analysis"))
	write("edited")
	observed := awaitRuntimeState(t, t.Context(), r.api, changes, "the observation", func(context.Context) (testsupport.FilewatchEventsV1Output, error) {
		return *pluginOutput[testsupport.FilewatchEventsV1Output](r, operation(testsupport.FilewatchEventsV1Method, struct{}{}), ""), nil
	}, func(current testsupport.FilewatchEventsV1Output) bool {
		return len(current) == 1 && (current[0].Refusal != nil || current[0].Destination != nil)
	})
	if refusal := observed[0].Refusal; refusal == nil || refusal.Code != protocol.ErrNotFound.Code() || refusal.Message == "" {
		t.Fatalf("the observation does not tell why no Run started: %+v", observed[0])
	}
	if current, _ := status(t.Context()); !watching(current) || current.DispatchError != nil {
		t.Fatalf("the refused start held up the rule: %+v", current)
	}
}
