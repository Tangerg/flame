package bootstrap

import (
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (r *poMCPRuntime) sessionInfo(id string) *protocol.SessionInfo {
	r.t.Helper()
	return r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: id}, "").(*protocol.SessionInfo)
}

// heldBy requires that one action holds the Session, and returns it.
func (r *poMCPRuntime) heldBy(id string) protocol.Effect {
	r.t.Helper()
	info := r.sessionInfo(id)
	unresolved := info.Current.Unresolved
	if len(unresolved) != 1 || unresolved[0].State != protocol.EffectUnknown || unresolved[0].AcknowledgedAt != (time.Time{}) ||
		info.Current.Start.Allowed || info.Current.Start.Reason != protocol.ErrEffectUnresolved.Code() {
		r.t.Fatalf("one unknown action should hold the session: %s", generatedJSON(r.t, info.Current))
	}
	return unresolved[0]
}

func (r *poMCPRuntime) free(id string) {
	r.t.Helper()
	if current := r.sessionInfo(id).Current; len(current.Unresolved) != 0 || !current.Start.Allowed {
		r.t.Fatalf("the session is still held: %s", generatedJSON(r.t, current))
	}
}

func (r *poMCPRuntime) acknowledge(session *protocol.SessionInfo, action protocol.Effect) protocol.Effect {
	r.t.Helper()
	acknowledged := r.must(delivery.SessionsAcknowledgeEffects, protocol.AcknowledgeEffectsRequest{
		SessionKey: session.Key(), EffectIDs: []string{action.ID},
	}, rand.Text()).(*protocol.AcknowledgedEffects).Effects
	if len(acknowledged) != 1 || acknowledged[0].ID != action.ID || acknowledged[0].State != protocol.EffectUnknown || acknowledged[0].AcknowledgedAt.IsZero() {
		r.t.Fatalf("acknowledgement = %s", generatedJSON(r.t, acknowledged))
	}
	return acknowledged[0]
}

// Nobody can tell what the call did. Its Session waits for the user, wherever its
// history goes, and continues as soon as the user has seen it.
func TestUnknownOutcomeHoldsItsSessionUntilAcknowledged(t *testing.T) {
	for _, test := range []struct {
		name   string
		answer http.HandlerFunc
		stop   bool
	}{
		{name: "server that drops the call", answer: func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }},
		{name: "stop before the server answers", stop: true, answer: func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := openCallingRuntime(t, approval.ModeYolo)
			received := make(chan struct{}, 2)
			f.connectServer(answerCalls(t, func(w http.ResponseWriter, r *http.Request) {
				received <- struct{}{}
				test.answer(w, r)
			}))
			run := f.start()
			if test.stop {
				waitForSignal(t, received, "the server to receive the call")
				run.stop()
			}
			if outcome := run.outcome(); outcome.Kind != runoutcome.Lost || outcome.LossReason != protocol.LossUnresolvedEffects {
				t.Fatalf("Run = %s, want it lost to an unknown action", generatedJSON(t, outcome))
			}
			call, action := run.lastCall(), f.heldBy(f.session.ID)
			if call.State != protocol.ItemFailed || call.Body.Problem == nil || call.Body.Problem.Code != protocol.ProblemOutcomeUnknown ||
				action.ID != call.ID || action.Title == "" || action.Problem == nil || action.Problem.Message != call.Body.Problem.Message {
				t.Fatalf("Tool call = %s, action = %s", generatedJSON(t, call), generatedJSON(t, action))
			}

			f.refusesToStart()
			if _, err := f.api.command[*protocol.Removed](t.Context(), "sessions.delete", deletionRequest(t, f.api, f.session.ID)); !errors.Is(err, protocol.ErrEffectUnresolved) {
				t.Fatalf("deleting the only evidence of an unknown action: %v", err)
			}
			held, err := f.api.exportArchive(t.Context(), f.session.ID)
			if err != nil {
				t.Fatal(err)
			}
			if review, err := previewArchive(t.Context(), f.Endpoint(), *held, ""); err != nil || !slices.Equal(review.BlockedBy, []string{protocol.ErrEffectUnresolved.Error()}) {
				t.Fatalf("replacing the only evidence of an unknown action = %+v, %v", review, err)
			}
			if _, err := restoreArchive(t.Context(), f.Endpoint(), *held); !errors.Is(err, protocol.ErrEffectUnresolved) {
				t.Fatalf("replacing the only evidence of an unknown action: %v", err)
			}
			fork := f.must(delivery.Name("history.fork"), protocol.Confirmation{Preview: reviewFork(t, f.Endpoint(), f.session.ID, "", "Copy", false).Preview}, fixtureCommandKey("fork")).(*protocol.Forked).Session

			f.poMCPRuntime = reopenPluginRuntime(t, f.poMCPRuntime, &f.cfg)
			if again := f.heldBy(f.session.ID); !reflect.DeepEqual(again, action) {
				t.Fatalf("restart changed the unknown action: %s, want %s", generatedJSON(t, again), generatedJSON(t, action))
			}
			acknowledged := f.acknowledge(f.session, action)
			if again := f.acknowledge(f.session, action); !reflect.DeepEqual(again, acknowledged) {
				t.Fatalf("a repeated acknowledgement = %s, want %s", generatedJSON(t, again), generatedJSON(t, acknowledged))
			}
			f.free(f.session.ID)
			f.acknowledge(f.sessionInfo(fork.ID), f.heldBy(fork.ID))
			f.free(fork.ID)

			seen, err := f.api.exportArchive(t.Context(), f.session.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := restoreArchive(t.Context(), f.Endpoint(), *seen); err != nil {
				t.Fatal(err)
			}
			f.poMCPRuntime = reopenPluginRuntime(t, f.poMCPRuntime, &f.cfg)
			f.free(f.session.ID)
			ended := f.must(delivery.RunsGet, getRunRequest(t, f.api, run.id), "").(*protocol.RunDetail)
			if !reflect.DeepEqual(ended.Effects, []protocol.Effect{acknowledged}) {
				t.Fatalf("restored action = %s, want %s", generatedJSON(t, ended.Effects), generatedJSON(t, acknowledged))
			}

			if outcome := f.start().outcome(); outcome.Kind != runoutcome.Completed {
				t.Fatalf("next Run = %s", generatedJSON(t, outcome))
			}
			told := toolResultNamed(f.asked.Load(), f.calls[0].Name)
			if told == nil || !told.IsError {
				t.Fatalf("the model was not told that its call failed: %+v", told)
			}
			if text, _ := told.Output.Text(); text != action.Problem.Message {
				t.Fatalf("the model was told %q, the user %q", text, action.Problem.Message)
			}
		})
	}
}

// refusesToStart checks that a refused start leaves its command key unused and
// reaches no model.
func (f *callingRuntime) refusesToStart() {
	f.t.Helper()
	asked := f.asked.Load()
	session := f.sessionInfo(f.session.ID)
	input, err := framevalue.EncodeJSON(protocol.StartRunRequest{
		Target: protocol.StartTarget{Kind: protocol.StartExisting, SessionID: session.ID, HistoryID: session.HistoryID, Condition: "unissued"},
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: "Go on."}},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	command, err := frame.NewCommandInvocation(rand.Text(), string(delivery.RunsStart), input)
	if err != nil {
		f.t.Fatal(err)
	}
	_, err = f.Endpoint().InvokeFrame(f.t.Context(), command, nil)
	if refusal, ok := frame.RefusalOf(err); !ok || refusal.Code != protocol.ErrEffectUnresolved.Code() || f.asked.Load() != asked {
		f.t.Fatalf("a held session started: %v", err)
	}
	lookup, err := f.api.query[*protocol.CommandLookup](f.t.Context(), "commands.get", protocol.GetCommandRequest{Key: command.CommandID()})
	if err != nil || lookup.State != protocol.LookupAbsent {
		f.t.Fatalf("the refusal consumed the command: %+v, %v", lookup, err)
	}
}

const (
	crashedCommandHome      = "FLAME_TEST_CRASHED_COMMAND_HOME"
	crashedCommandRunner    = "FLAME_TEST_CRASHED_COMMAND_RUNNER"
	crashedCommandWorkspace = "FLAME_TEST_CRASHED_COMMAND_WORKSPACE"
)

func TestCrashDuringACommandHelper(t *testing.T) {
	home := os.Getenv(crashedCommandHome)
	if home == "" {
		return
	}
	cfg := testRuntimeConfigAt(t, home, os.Getenv(crashedCommandRunner))
	cfg.approvalMode, cfg.defaultWorkspacePath = approval.ModeYolo, os.Getenv(crashedCommandWorkspace)
	f := connectCallingModel(t, cfg, shellCall("printf reached > started; sleep 60", false))
	f.session = f.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, f.api, f.workspace()), Title: "Interrupted command",
	}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	started := f.reached("started")
	f.start()
	started()
	os.Exit(commandCrashExit)
}

func TestCrashDuringACommandHoldsItsSession(t *testing.T) {
	home, runnerDirectory, workspace := disttest.TempDirectory(t), disttest.TempDirectory(t), t.TempDir()
	testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), runnerDirectory)
	requireCrash(t, "TestCrashDuringACommandHelper",
		crashedCommandHome+"="+home, crashedCommandRunner+"="+runnerDirectory, crashedCommandWorkspace+"="+workspace)

	cfg := testRuntimeConfigAt(t, home, runnerDirectory)
	cfg.approvalMode, cfg.defaultWorkspacePath = approval.ModeYolo, workspace
	f := connectCallingModel(t, cfg)
	catalog := f.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard])
	if len(catalog.Data) != 1 {
		t.Fatalf("sessions after the crash = %+v", catalog.Data)
	}
	f.session = f.sessionInfo(catalog.Data[0].ID)
	if latest := f.session.Current.Latest; latest == nil || latest.Outcome == nil || latest.Outcome.Kind != runoutcome.Lost {
		t.Fatalf("Run after the crash = %s, want lost", generatedJSON(t, f.session.Current))
	}
	action := f.heldBy(f.session.ID)
	if action.Title == "" || !strings.Contains(action.Target, "sleep 60") {
		t.Fatalf("the unknown action does not name the command: %s", generatedJSON(t, action))
	}
	f.refusesToStart()
	f.acknowledge(f.session, action)
	if outcome := f.start().outcome(); outcome.Kind != runoutcome.Completed {
		t.Fatalf("next Run = %s", generatedJSON(t, outcome))
	}
}
