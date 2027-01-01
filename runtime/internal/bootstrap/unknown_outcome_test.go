package bootstrap

import (
	"context"
	"crypto/rand"
	"errors"
	"iter"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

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
	if len(unresolved) != 1 || !unresolved[0].AcknowledgedAt.IsZero() ||
		info.Current.Start != (protocol.Action{Reason: protocol.ErrEffectUnresolved.Code()}) {
		r.t.Fatalf("one unknown action should hold the session: %s", generatedJSON(r.t, info.Current))
	}
	return unresolved[0]
}

func (r *poMCPRuntime) free(id string) {
	r.t.Helper()
	if current := r.sessionInfo(id).Current; len(current.Unresolved) != 0 || !current.Start.Allowed() {
		r.t.Fatalf("the session is still held: %s", generatedJSON(r.t, current))
	}
}

func (r *poMCPRuntime) acknowledge(session *protocol.SessionInfo, action protocol.Effect) protocol.Effect {
	r.t.Helper()
	acknowledged := r.must(delivery.SessionsAcknowledgeEffects, protocol.AcknowledgeEffectsRequest{
		SessionKey: session.Key(), EffectIDs: []string{action.ID},
	}, rand.Text()).(*protocol.AcknowledgedEffects).Effects
	if len(acknowledged) != 1 || acknowledged[0].ID != action.ID || acknowledged[0].AcknowledgedAt.IsZero() {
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
		{name: "server_that_drops_the_call", answer: func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }},
		{name: "stop_before_the_server_answers", stop: true, answer: func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }},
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
			if outcome := run.end(); outcome.Kind != runoutcome.Lost || outcome.LossReason != protocol.LossUnresolvedEffects {
				t.Fatalf("Run = %s, want it lost to an unknown action", generatedJSON(t, outcome))
			}
			call, action := run.lastCall(), f.heldBy(f.session.ID)
			if call.State != protocol.ItemFailed || call.Body.Problem == nil || call.Body.Problem.Code != protocol.ProblemOutcomeUnknown ||
				action.ID != call.ID || action.Tool != *call.Body.Tool {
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
			if _, err := f.api.command[*protocol.AcknowledgedEffects](t.Context(), delivery.SessionsAcknowledgeEffects, protocol.AcknowledgeEffectsRequest{
				SessionKey: f.session.Key(), EffectIDs: []string{action.ID, f.heldBy(fork.ID).ID},
			}); !errors.Is(err, protocol.ErrNotFound) {
				t.Fatalf("acknowledging actions from two sessions: %v", err)
			}
			f.heldBy(f.session.ID)
			acknowledged := f.acknowledge(f.session, action)

			ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
			defer cancel()
			_, changes, err := f.api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](ctx, "runtime.watch", protocol.WatchRuntimeRequest{
				Topics: []protocol.Topic{{Name: protocol.TopicSessions}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if again := f.acknowledge(f.session, action); !reflect.DeepEqual(again, acknowledged) {
				t.Fatalf("a repeated acknowledgement = %s, want %s", generatedJSON(t, again), generatedJSON(t, acknowledged))
			}
			f.free(f.session.ID)
			f.acknowledge(f.sessionInfo(fork.ID), f.heldBy(fork.ID))
			f.free(fork.ID)
			next, stop := iter.Pull2(changes)
			event, err, ok := next()
			stop()
			if !ok || err != nil || event.SessionID() != fork.ID {
				t.Fatalf("only the fork changed, got %s: %v", generatedJSON(t, event), errors.Join(err, context.Cause(ctx)))
			}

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

			if outcome := f.start().end(); outcome.Kind != runoutcome.Completed {
				t.Fatalf("next Run = %s", generatedJSON(t, outcome))
			}
			told := toolResultNamed(f.asked.Load(), f.calls[0].Name)
			if told == nil || !told.IsError {
				t.Fatalf("the model was not told that its call failed: %+v", told)
			}
			if text, _ := told.Output.Text(); !strings.Contains(text, call.Body.Problem.Message) {
				t.Fatalf("the model was told %q, the user %q", text, call.Body.Problem.Message)
			}
		})
	}
}

// refusesToStart checks that a refused start leaves its command key unused and
// reaches no model.
func (r *callingRuntime) refusesToStart() {
	r.t.Helper()
	asked := r.asked.Load()
	session := r.sessionInfo(r.session.ID)
	input, err := framevalue.EncodeJSON(protocol.StartRunRequest{
		Target: protocol.StartTarget{Kind: protocol.StartExisting, SessionID: session.ID, HistoryID: session.HistoryID, Condition: "unissued"},
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: "Go on."}},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	command, err := frame.NewCommandInvocation(rand.Text(), string(delivery.RunsStart), input)
	if err != nil {
		r.t.Fatal(err)
	}
	_, err = r.Endpoint().InvokeFrame(r.t.Context(), command, nil)
	if refusal, ok := frame.RefusalOf(err); !ok || refusal.Code != protocol.ErrEffectUnresolved.Code() || r.asked.Load() != asked {
		r.t.Fatalf("a held session started: %v", err)
	}
	lookup, err := r.api.query[*protocol.CommandLookup](r.t.Context(), "commands.get", protocol.GetCommandRequest{Key: command.CommandID()})
	if err != nil || lookup.State != protocol.LookupAbsent {
		r.t.Fatalf("the refusal consumed the command: %+v, %v", lookup, err)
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
	f.openSession()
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
	if last := f.session.LastRoot; last == nil || last.Outcome.Kind != runoutcome.Lost {
		t.Fatalf("Run after the crash = %s, want lost", generatedJSON(t, f.session))
	}
	action := f.heldBy(f.session.ID)
	if action.Title == "" || !strings.Contains(action.Target, "sleep 60") {
		t.Fatalf("the unknown action does not name the command: %s", generatedJSON(t, action))
	}
	f.refusesToStart()
	f.acknowledge(f.session, action)
	if outcome := f.start().end(); outcome.Kind != runoutcome.Completed {
		t.Fatalf("next Run = %s", generatedJSON(t, outcome))
	}
}

func TestEarlierRunKeepsTheSessionHoldOutsideItsHistory(t *testing.T) {
	f := openCallingRuntime(t, approval.ModeYolo)
	earlier := f.start()
	if result := earlier.end(); result.Kind != runoutcome.Completed {
		t.Fatalf("first turn: %v", result)
	}
	f.connectServer(answerCalls(t, func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	if result := f.start().end(); result.Kind != runoutcome.Lost {
		t.Fatalf("interrupted call: %v", result)
	}
	effect := f.heldBy(f.session.ID)
	view, err := f.api.query[*protocol.SessionView](t.Context(), "sessions.snapshot", protocol.GetSessionSnapshotRequest{
		SessionID: f.session.ID, RootRunID: earlier.id, ItemLimit: new(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Info.Current.Unresolved) != 1 || view.Info.Current.Unresolved[0].ID != effect.ID || view.Info.Current.Start.Allowed() {
		t.Fatal("the earlier view hid the unresolved action")
	}
	if view.Items.NextCursor == "" || len(view.Items.Data) != 1 || view.Items.Data[0].RunID != earlier.id {
		t.Fatalf("first page of earlier turn contains %d items, want only its latest item", len(view.Items.Data))
	}
}
