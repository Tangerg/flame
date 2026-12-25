//go:build darwin || linux

package bootstrap

import (
	"bufio"
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func TestScheduleCreateRecoversAcrossSIGKILLCuts(t *testing.T) {
	deployment := testsupport.CurrentDistribution(t)
	for _, cut := range []testsupport.ScheduleCrashPhase{
		testsupport.ScheduleCrashCommit,
		testsupport.ScheduleCrashQuery,
		testsupport.ScheduleCrashResolution,
		testsupport.ScheduleCrashEdited,
		testsupport.ScheduleCrashAbsent,
		testsupport.ScheduleCrashConflict,
		testsupport.ScheduleCrashMalformed,
		testsupport.ScheduleCrashDisabled,
	} {
		t.Run(string(cut), func(t *testing.T) {
			home := disttest.TempDirectory(t)
			testsupport.StartRecoveryRunner(t, deployment, filepath.Join(home, "runner"))
			source, evidence := probeFirstParty(t, "schedules", messageFault{mode: "durable"})
			if err := syscall.Mkfifo(evidence+".ready", 0600); err != nil {
				t.Fatal(err)
			}
			ready, err := os.OpenFile(evidence+".ready", os.O_RDWR, 0600)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := ready.Close(); err != nil {
					t.Error(err)
				}
			})

			t.Setenv(localruntime.ProductRootVariable, home)
			t.Setenv("FLAME_TEST_SCHEDULE_SOURCE", source)
			t.Setenv("FLAME_TEST_SCHEDULE_EVIDENCE", evidence)
			helper := scheduleCrashHelper{evidence: evidence, ready: ready}
			initial, title := testsupport.ScheduleCrashCommit, "original title"
			if cut == testsupport.ScheduleCrashEdited {
				t.Setenv("FLAME_TEST_SCHEDULE_EDITED", "1")
				initial, title = cut, "edited title"
			}
			helper.run(t, initial)
			stores := scheduleStores(t)
			receipt, err := stores.CommandAcceptances.Lookup(t.Context(), scheduleCrashKey)
			acceptance, recorded := receipt.Accepted()
			if err != nil || !recorded {
				t.Fatalf("original opening: %+v,%v", receipt, err)
			}
			originalRun, found, err := stores.Runs.Run(t.Context(), acceptance.RunID)
			if err != nil || !found || originalRun.State() != run.Running {
				t.Fatalf("original Run: %+v,%v", originalRun, err)
			}
			items, err := stores.Transcript.List(t.Context(), acceptance.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			original, originalSource := requireScheduleCreate(t, items, transcript.ItemRunning)
			server, remote, ok := originalSource.MCP()
			_, installed := server.Origin().Installation()
			if !ok || !installed || remote.String() != "create" {
				t.Fatalf("original Tool lost its installed source: %v", originalSource)
			}
			scopeRoot := (scoperun.StartID{Scope: acceptance.SessionID.String(), Key: acceptance.RunID.String()}).Root()
			checkpoint, err := stores.ExecutorCheckpoints.LoadCheckpoint(t.Context(), scopeRoot.String())
			if err != nil {
				t.Fatalf("original Run's checkpoint: %v", err)
			}
			originalHead, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(t.Context(), checkpoint.SessionID, checkpoint.RootMemberID)
			if err != nil || !found {
				t.Fatalf("original head: %t,%v", found, err)
			}
			originalTree, err := storedScopeLog(t.Context(), stores.ExecutorCheckpoints, originalHead)
			if err != nil {
				t.Fatal(err)
			}
			var originalEffect scoperun.EffectID
			var originalEffects []scoperun.EffectID
			for _, intent := range createIntents(t, originalTree, originalTree.Root) {
				if intent.continuationOf != originalEffect {
					t.Fatal("original create call has multiple independent effect intents")
				}
				originalEffect = intent.id
				originalEffects = append(originalEffects, intent.id)
			}
			if !originalEffect.Valid() {
				t.Fatal("original create effect is unavailable")
			}
			if err := stores.Close(); err != nil {
				t.Fatal(err)
			}
			switch cut {
			case testsupport.ScheduleCrashDisabled:
				helper.run(t, testsupport.ScheduleCrashDisable)
			case testsupport.ScheduleCrashQuery, testsupport.ScheduleCrashResolution:
				helper.run(t, cut)
			}
			if cut == testsupport.ScheduleCrashResolution {
				assertScheduleResolutionCommitted(t, checkpoint.SessionID.String(), checkpoint.RootMemberID, originalEffect)
			}
			final := testsupport.ScheduleCrashFinish
			if cut.Inconclusive() {
				final = cut
			}
			helper.run(t, final)
			stores = scheduleStores(t)
			current, err := stores.CommandAcceptances.Lookup(t.Context(), scheduleCrashKey)
			confirmed, recorded := current.Accepted()
			if err != nil || !recorded || !confirmed.Equal(acceptance) {
				t.Fatalf("recovery changed opening identity: %+v,%v", confirmed, err)
			}
			recoveredRun, found, err := stores.Runs.Run(t.Context(), confirmed.RunID)
			if err != nil || !found {
				t.Fatalf("recovered Run is missing: %v", err)
			}
			wantCalls, calls := 3, 0
			if cut.Inconclusive() {
				wantCalls = 2
			}
			if err := stores.ModelCalls.Visit(t.Context(), acceptance.SessionID, time.Time{}, time.Now(), func(call modelcall.Record) error {
				if call.RunID == recoveredRun.ID() {
					calls++
				}
				return nil
			}); err != nil || calls != wantCalls {
				t.Fatalf("the recovered Run made %d model calls, want %d: %v", calls, wantCalls, err)
			}
			finalHead, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(t.Context(), originalHead.SessionID, originalHead.RootID)
			if err != nil {
				t.Fatalf("final head: %t,%v", found, err)
			}
			if cut == testsupport.ScheduleCrashDisabled {
				_, contextErr := stores.ExecutorCheckpoints.LoadCheckpoint(t.Context(), scopeRoot.String())
				if found || !errors.Is(contextErr, runs.ErrExecutorCheckpointNotFound) {
					t.Fatalf("unrecoverable execution retained a continuation: head=%t error=%v", found, contextErr)
				}
			} else {
				if !found {
					t.Fatal("recovered execution lost its original head")
				}
				finalTree, err := storedScopeLog(t.Context(), stores.ExecutorCheckpoints, finalHead)
				if err != nil {
					t.Fatal(err)
				}
				var retained []scoperun.EffectID
				for _, intent := range createIntents(t, finalTree, originalTree.Root) {
					if !slices.Contains(originalEffects, intent.id) {
						t.Fatal("recovery prepared another create effect")
					}
					retained = append(retained, intent.id)
				}
				if !slices.Equal(retained, originalEffects) || finalTree.Root != originalTree.Root {
					t.Fatal("recovery replaced the original effect or process tree")
				}
			}
			items, err = stores.Transcript.List(t.Context(), acceptance.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			wantStatus := transcript.ItemCompleted
			if cut.Inconclusive() {
				wantStatus = transcript.ItemIncomplete
			}
			recovered, recoveredSource := requireScheduleCreate(t, items, wantStatus)
			if recoveredSource != originalSource || recovered.ID() != original.ID() {
				t.Fatalf("recovery replaced Tool %v from %v with %v from %v", original.ID(), originalSource, recovered.ID(), recoveredSource)
			}
			raw, err := os.ReadFile(evidence + "." + string(initial))
			if err != nil {
				t.Fatal(err)
			}
			var witness struct {
				Response struct {
					Result struct {
						Output struct {
							Details framevalue.JSON `json:"details"`
						} `json:"output"`
					} `json:"result"`
				} `json:"response"`
			}
			if err := json.Unmarshal(raw, &witness); err != nil {
				t.Fatal(err)
			}
			created := wireSchedule(t, witness.Response.Result.Output.Details)
			var snapshot testsupport.SchedulesCreateV2Output
			if err := json.Unmarshal(created.Bytes(), &snapshot); err != nil || snapshot.Title != title {
				t.Fatalf("the backend did not commit the original create: %s, %v", created, err)
			}
			if cut.Inconclusive() {
				if call, _ := recovered.ToolCall(); !call.OutcomeUnknown() {
					t.Fatalf("inconclusive proof decided the create: %+v", call.Failure)
				}
				if _, err := os.Stat(filepath.Join(home, "recovered-model-result.json")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("inconclusive evidence became a model result: %v", err)
				}
				return
			}
			result, err := os.ReadFile(filepath.Join(home, "recovered-model-result.json"))
			if err != nil {
				t.Fatal(err)
			}
			restored, err := framevalue.ParseJSON(result)
			if err != nil {
				t.Fatal(err)
			}
			if restored := wireSchedule(t, restored); restored != created {
				t.Fatalf("recovered model result differs from the committed result: recovered=%s committed=%s", restored, created)
			}
			if cut == testsupport.ScheduleCrashResolution {
				if _, err := os.Stat(evidence + "." + string(testsupport.ScheduleCrashFinish)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("a committed Scope settlement was queried again: %v", err)
				}
			}
		})
	}
}

// scheduleCrashHelper re-executes the Runtime crash helper for one phase. A
// killing run waits for the helper to report its durable cut on the ready
// FIFO and then SIGKILLs it; any other run must exit cleanly.
type scheduleCrashHelper struct {
	evidence string
	ready    *os.File
}

func (h scheduleCrashHelper) run(t *testing.T, phase testsupport.ScheduleCrashPhase) {
	t.Helper()
	if err := os.WriteFile(h.evidence+".phase", []byte(string(phase)), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestScheduleRecoveryCrashHelper$", "-test.timeout=35s")
	command.Env = testsupport.CrashHelperEnvironment(t, "FLAME_TEST_SCHEDULE_CRASH="+string(phase))
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	switch phase {
	case testsupport.ScheduleCrashCommit, testsupport.ScheduleCrashEdited, testsupport.ScheduleCrashQuery, testsupport.ScheduleCrashResolution:
		h.awaitCut(t, ctx, phase, command, done, &output)
		if err := command.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		var exit *exec.ExitError
		if err := <-done; !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Fatalf("%s was not killed: %v", phase, err)
		}
	default:
		if err := <-done; err != nil {
			t.Fatalf("fresh Runtime: %v\n%s", err, output.String())
		}
	}
}

// awaitCut waits until the helper reports that it reached its durable cut.
func (h scheduleCrashHelper) awaitCut(t *testing.T, ctx context.Context, phase testsupport.ScheduleCrashPhase, command *exec.Cmd, done <-chan error, output *bytes.Buffer) {
	t.Helper()
	barrier := make(chan error, 1)
	go func() {
		_, err := bufio.NewReader(h.ready).ReadString('\n')
		barrier <- err
	}()
	select {
	case err := <-barrier:
		if err != nil {
			t.Fatal(err)
		}
	case err := <-done:
		t.Fatalf("%s exited before its durable cut: %v\n%s", phase, err, output.String())
	case <-ctx.Done():
		_ = command.Process.Kill()
		<-done
		t.Fatalf("%s did not reach its durable cut\n%s", phase, output.String())
	}
}

func scheduleStores(t *testing.T) *persistence.Bundle {
	t.Helper()
	stores := openProtocolStores(t)
	t.Cleanup(func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	})
	return stores
}

func assertScheduleResolutionCommitted(t *testing.T, sessionID, rootID string, original scoperun.EffectID) {
	t.Helper()
	stores := openProtocolStores(t)
	defer func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	}()
	head, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(t.Context(), testsupport.MustSessionID(sessionID), rootID)
	if err != nil || !found {
		t.Fatalf("resolution cut: found=%t error=%v", found, err)
	}
	tree, err := storedScopeLog(t.Context(), stores.ExecutorCheckpoints, head)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range tree.Entries {
		settled, ok := entry.Record.(scoperun.EffectSettled)
		if ok && settled.ID == original && settled.Outcome.Status() == scoperun.SettlementStatusSucceeded {
			return
		}
	}
	t.Fatal("SIGKILL preceded the original create Effect's committed resolution")
}

// wireSchedule reads a schedule the model saw, in snake_case, with the owner's
// published spelling.
func wireSchedule(t *testing.T, model framevalue.JSON) framevalue.JSON {
	t.Helper()
	wire, err := pluginsdk.WireInput[testsupport.SchedulesCreateV2Output](model)
	if err != nil {
		t.Fatal(err)
	}
	return wire
}

func requireScheduleCreate(t *testing.T, items []transcript.Item, status transcript.ItemStatus) (transcript.Item, tool.Ref) {
	t.Helper()
	var created transcript.Item
	var source tool.Ref
	count := 0
	for _, item := range items {
		if call, ok := item.ToolCall(); ok && call.Invocation.Name == "schedules_create" {
			count++
			created, source = item, call.Invocation.Source
		}
	}
	if count != 1 {
		t.Fatalf("schedules_create Items=%d, want 1", count)
	}
	if created.ID().IsZero() || created.Status() != status {
		t.Fatalf("schedules_create Item=%+v, want status %v", created, status)
	}
	return created, source
}

type createIntent struct {
	id, continuationOf scoperun.EffectID
}

// createIntents lists the schedules_create effect intents the root process
// stepped, in log order.
func createIntents(t *testing.T, tree scoperun.Log, root scoperun.ProcessID) []createIntent {
	t.Helper()
	var intents []createIntent
	for _, entry := range tree.Entries {
		stepped, ok := entry.Record.(scoperun.Stepped)
		if !ok || stepped.Process != root {
			continue
		}
		for intent := range stepped.Intents() {
			dispatch, err := interaction.DecodeDispatchIntent(intent.Effect)
			if err != nil {
				t.Fatal(err)
			}
			if call, tool := dispatch.(interaction.ToolCallIntent); tool && call.Call.Name == "schedules_create" {
				intents = append(intents, createIntent{id: intent.ID, continuationOf: call.ContinuationOf})
			}
		}
	}
	return intents
}

func storedScopeLog(ctx context.Context, store runs.ExecutionTreeStore, head runs.ExecutionTreeHead) (scoperun.Log, error) {
	root, err := scoperun.ParseProcessID(head.RootID)
	if err != nil {
		return scoperun.Log{}, err
	}
	encoded, err := store.ReadExecutionEntries(ctx, head, 0)
	if err != nil {
		return scoperun.Log{}, err
	}
	entries, err := encoded.Decode()
	if err != nil {
		return scoperun.Log{}, err
	}
	history := scoperun.Log{Root: root, Entries: entries}
	return history, history.Validate()
}
