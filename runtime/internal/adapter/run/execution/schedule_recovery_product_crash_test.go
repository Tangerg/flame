//go:build darwin || linux

package execution_test

import (
	"bufio"
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"syscall"
	"testing"
	"time"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

const scheduleCrashKey = "schedule-crash-start"

// scheduleCut is one SIGKILL placement around the original create and the
// recovery outcome it must produce. Phases name the message-loss probe's stages.
type scheduleCut struct {
	name string
	// edited approves the create with an edited title before the first cut.
	edited bool
	// recutAt kills the recovering Runtime once more at that phase.
	recutAt testsupport.ScheduleCrashPhase
	// settled marks a recut that lands after Scope committed the resolution,
	// so recovery must not query the receipt again.
	settled bool
	// disables withdraws the schedules installation before recovery.
	disables bool
	// final is the phase recovery finishes under; an inconclusive one keeps
	// faulting the receipt it recovers through.
	final testsupport.ScheduleCrashPhase
}

var scheduleCuts = []scheduleCut{
	{name: "commit", final: testsupport.ScheduleCrashFinish},
	{name: "query", recutAt: testsupport.ScheduleCrashQuery, final: testsupport.ScheduleCrashFinish},
	{name: "resolution", recutAt: testsupport.ScheduleCrashResolution, settled: true, final: testsupport.ScheduleCrashFinish},
	{name: "edited", edited: true, final: testsupport.ScheduleCrashFinish},
	{name: "absent", final: testsupport.ScheduleCrashAbsent},
	{name: "conflict", final: testsupport.ScheduleCrashConflict},
	{name: "malformed", final: testsupport.ScheduleCrashMalformed},
	{name: "disabled", disables: true, final: testsupport.ScheduleCrashDisabled},
}

func (c scheduleCut) initialPhase() testsupport.ScheduleCrashPhase {
	if c.edited {
		return testsupport.ScheduleCrashEdited
	}
	return testsupport.ScheduleCrashCommit
}

func (c scheduleCut) inconclusive() bool {
	return c.final.Inconclusive()
}

func (c scheduleCut) title() string {
	if c.edited {
		return "edited title"
	}
	return "original title"
}

func TestScheduleCreateRecoversAcrossSIGKILLCuts(t *testing.T) {
	module, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	distribution := disttest.TempDirectory(t)
	binary := filepath.Join(distribution, "bootstrap.test")
	build := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", binary, "./internal/bootstrap")
	build.Dir = module
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build Runtime fixture: %v\n%s", err, output)
	}
	deployment, err := localruntime.DistributionAt(distribution)
	if err != nil {
		t.Fatal(err)
	}
	if err := testsupport.PrepareFirstPartyPackages(t.Context(), deployment); err != nil {
		t.Fatalf("prepare Runtime distribution: %v", err)
	}
	packages := deployment.PluginDirectory()

	for _, cut := range scheduleCuts {
		t.Run(cut.name, func(t *testing.T) {
			home := disttest.TempDirectory(t)
			testsupport.StartRecoveryRunner(t, deployment, filepath.Join(home, "runner"))
			source, evidence := scheduleLossPackage(t, module, packages)
			if err := syscall.Mkfifo(evidence+".ready", 0600); err != nil {
				t.Fatal(err)
			}
			ready, err := os.OpenFile(evidence+".ready", os.O_RDWR, 0600)
			if err != nil {
				t.Fatal(err)
			}
			defer ready.Close()

			helper := scheduleCrashHelper{
				binary: binary, home: home, source: source, evidence: evidence,
				edited: cut.edited, ready: ready,
			}
			initial := cut.initialPhase()
			helper.run(t, initial, true)
			stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
			if err != nil {
				t.Fatal(err)
			}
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
			var originalTool identity.ItemID
			var originalSource tool.Ref
			for _, created := range createToolItems(items) {
				originalTool, originalSource = created.item.ID(), created.invocation.Source
				server, remote, ok := originalSource.MCP()
				_, installed := server.Origin().Installation()
				if !ok || !installed || remote.String() != "create" {
					t.Fatalf("original Tool lost its installed source: %v", originalSource)
				}
				if created.item.Status() != transcript.ItemRunning {
					t.Fatalf("original Tool was already terminal: %+v", created.item)
				}
			}
			if originalTool.IsZero() {
				t.Fatal("original Tool Item was not committed")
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
			if cut.disables {
				helper.run(t, testsupport.ScheduleCrashDisable, false)
			}
			if cut.recutAt != "" {
				helper.run(t, cut.recutAt, true)
			}
			if cut.settled {
				assertScheduleResolutionCommitted(t, home, checkpoint.SessionID.String(), checkpoint.RootMemberID, originalEffect)
			}
			helper.run(t, cut.final, false)
			stores, err = persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
			if err != nil {
				t.Fatal(err)
			}
			defer stores.Close()
			current, err := stores.CommandAcceptances.Lookup(t.Context(), scheduleCrashKey)
			confirmed, recorded := current.Accepted()
			if err != nil || !recorded || !confirmed.Equal(acceptance) {
				t.Fatalf("recovery changed opening identity: %+v,%v", confirmed, err)
			}
			recoveredRun, found, err := stores.Runs.Run(t.Context(), confirmed.RunID)
			if err != nil || !found {
				t.Fatalf("recovered Run is missing: %v", err)
			}
			steps := 3
			if cut.inconclusive() {
				steps = 2
			}
			if recoveredRun.Metrics().Steps() != steps {
				t.Fatalf("model steps=%d, want the original two calls and one continuation", recoveredRun.Metrics().Steps())
			}
			finalHead, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(t.Context(), originalHead.SessionID, originalHead.RootID)
			if err != nil {
				t.Fatalf("final head: %t,%v", found, err)
			}
			if cut.disables {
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
			if cut.inconclusive() {
				wantStatus = transcript.ItemIncomplete
			}
			recovered := createToolItems(items)
			for _, created := range recovered {
				if created.invocation.Source != originalSource {
					t.Fatalf("recovery replaced Tool source %v with %v", originalSource, created.invocation.Source)
				}
				if created.item.ID() != originalTool || created.item.Status() != wantStatus {
					t.Fatalf("recovery replaced the original Tool Item: %+v", created.item)
				}
			}
			if len(recovered) != 1 {
				t.Fatalf("canonical create Items=%d", len(recovered))
			}
			raw, err := os.ReadFile(evidence + "." + string(initial))
			if err != nil {
				t.Fatal(err)
			}
			var witness struct {
				DataDirectory string `json:"dataDirectory"`
				Request       struct {
					Params sdk.CallToolParamsRaw `json:"params"`
				} `json:"request"`
				Response struct {
					Result struct {
						StructuredContent framevalue.JSON `json:"structuredContent"`
					} `json:"result"`
				} `json:"response"`
			}
			if err := json.Unmarshal(raw, &witness); err != nil {
				t.Fatal(err)
			}
			created := readScheduleOwner(t, packages, witness.DataDirectory, witness.Request.Params, cut.title())
			if live := wireSchedule(t, witness.Response.Result.StructuredContent); live != created {
				t.Fatalf("live model result differs from the owner's snapshot: live=%s owner=%s", live, created)
			}
			if cut.inconclusive() {
				if !cut.disables && len(recoveredRun.UnresolvedEffects()) != 1 {
					t.Fatalf("inconclusive proof lost its Unknown Effect: %+v", recoveredRun.UnresolvedEffects())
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
				t.Fatalf("recovered model result differs from the owner's snapshot: recovered=%s owner=%s", restored, created)
			}
			if cut.settled {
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
	binary, home, source, evidence string
	edited                         bool
	ready                          *os.File
}

func (h scheduleCrashHelper) run(t *testing.T, phase testsupport.ScheduleCrashPhase, kill bool) {
	t.Helper()
	if err := os.WriteFile(h.evidence+".phase", []byte(string(phase)), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, h.binary, "-test.run=^TestScheduleRecoveryCrashHelper$", "-test.timeout=35s")
	command.Env = testsupport.CrashHelperEnvironment(t, localruntime.ProductRootVariable+"="+h.home, "FLAME_TEST_SCHEDULE_CRASH="+string(phase), "FLAME_TEST_SCHEDULE_SOURCE="+h.source, "FLAME_TEST_SCHEDULE_EVIDENCE="+h.evidence, disttest.DirectoryVariable+"="+filepath.Dir(h.binary))
	if h.edited {
		command.Env = append(command.Env, "FLAME_TEST_SCHEDULE_EDITED=1")
	}
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	if !kill {
		if err := <-done; err != nil {
			t.Fatalf("fresh Runtime: %v\n%s", err, output.String())
		}
		return
	}
	h.awaitCut(t, ctx, phase, command, done, &output)
	if err := command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	var exit *exec.ExitError
	if err := <-done; !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("%s was not killed: %v", phase, err)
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

func assertScheduleResolutionCommitted(t *testing.T, home, sessionID, rootID string, original scoperun.EffectID) {
	t.Helper()
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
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

func scheduleLossPackage(t *testing.T, module, packages string) (string, string) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "schedules")
	if err := os.CopyFS(source, os.DirFS(filepath.Join(packages, "schedules"))); err != nil {
		t.Fatal(err)
	}
	evidence := filepath.Join(t.TempDir(), "cut")
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags=-s -w", "-o", filepath.Join(source, "bin/message-loss"), "./testdata/managed-message-loss")
	build.Dir = filepath.Join(module, "internal/bootstrap")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cut proxy: %v\n%s", err, output)
	}
	descriptor, err := json.Marshal(map[string]any{"$schema": "https://agent-plugins.org/schemas/1.0.0/mcp.schema.json", "mcpServers": map[string]any{"schedules": map[string]any{"type": "stdio", "command": "./bin/message-loss", "args": []string{evidence, "./bin/schedules", "", "", "durable"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "mcp.json"), descriptor, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := pluginpackage.BuildRelease(t.Context(), source, pluginpackage.BuildTarget{OS: goruntime.GOOS, Arch: goruntime.GOARCH}, io.Discard, delivery.Contract().HasUnaryQuery); err != nil {
		t.Fatalf("build the actual message-loss release: %v", err)
	}
	return source, evidence
}

func readScheduleOwner(t *testing.T, packages, dataDirectory string, original sdk.CallToolParamsRaw, title string) framevalue.JSON {
	t.Helper()
	command := exec.CommandContext(t.Context(), filepath.Join(packages, "schedules", "bin", "schedules"))
	command.Env = append(os.Environ(), "PLUGIN_DATA="+dataDirectory)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	client := sdk.NewClient(&sdk.Implementation{Name: "schedule-owner-check"}, nil)
	if err := pluginmcp.RegisterClient(client); err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(t.Context(), &sdk.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatalf("connect original backend: %v\n%s", err, stderr.String())
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := pluginmcp.SetUp(t.Context(), session, []pluginmcp.SetupContribution{}, sdk.ParamsBase{}); err != nil {
		t.Fatal(err)
	}
	if err := pluginmcp.Activate(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	contract, err := plugincontract.ParseCapability([]byte(testsupport.SchedulesCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	page, err := testsupport.CallCapability[testsupport.SchedulesListV2Input, testsupport.SchedulesListV2Output](t.Context(), session, contract, "schedules", testsupport.SchedulesListV2Method, "", testsupport.SchedulesListV2Input{}, sdk.ParamsBase{})
	if err != nil || len(page.Rows) != 1 || page.NextCursor != "" || page.Rows[0].Id == "" || page.Rows[0].Title != title {
		t.Fatalf("original backend creation: %+v, %v", page, err)
	}
	listed, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name: "list", Arguments: protocol.PageQuery{Limit: new(1)}, Meta: original.Meta,
	})
	if err != nil || listed.IsError {
		t.Fatalf("list one schedule through the installed tool: %+v, %v", listed, err)
	}
	published, err := framevalue.EncodeJSON(page)
	if err != nil {
		t.Fatal(err)
	}
	modelPage, err := framevalue.EncodeJSON(listed.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	// The model reads the same page with snake_case keys.
	toolPage, err := pluginsdk.WireInput[testsupport.SchedulesListV2Output](modelPage)
	if err != nil || toolPage != published {
		t.Fatalf("model and typed pages differ: tool=%s typed=%s err=%v", toolPage, published, err)
	}
	var invocation framecall.Invocation
	if err := json.Unmarshal(original.Meta[pluginmcp.InvocationMetadataKey], &invocation, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	ctx, err := pluginmcp.WithInvocation(t.Context(), invocation)
	if err != nil {
		t.Fatal(err)
	}
	input, err := framevalue.ParseJSON(original.Arguments)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := pluginsdk.ReadToolReceipt(ctx, session, invocation.ID, original.Name, input)
	if err != nil || receipt == nil {
		t.Fatalf("committed original Tool receipt: %v, %v", receipt, err)
	}
	owner, err := framevalue.EncodeJSON(page.Rows[0])
	if err != nil {
		t.Fatal(err)
	}
	details, err := framevalue.EncodeJSON(receipt.Details)
	if err != nil {
		t.Fatal(err)
	}
	if replayed := wireSchedule(t, details); replayed != owner {
		t.Fatalf("durable receipt differs from the owner's snapshot: receipt=%s owner=%s", replayed, owner)
	}
	return owner
}

// wireSchedule reads a schedule the model saw, in snake_case, with the owner's
// published spelling.
func wireSchedule(t *testing.T, model framevalue.JSON) framevalue.JSON {
	t.Helper()
	wire, err := pluginsdk.WireInput[testsupport.SchedulesSnapshot](model)
	if err != nil {
		t.Fatal(err)
	}
	return wire
}

type createToolItem struct {
	item       transcript.Item
	invocation transcript.ToolInvocation
}

// createToolItems lists the transcript's schedules_create Tool Items in order.
func createToolItems(items []transcript.Item) []createToolItem {
	var created []createToolItem
	for _, item := range items {
		if call, ok := item.ToolCall(); ok && call.Invocation.Name == "schedules_create" {
			created = append(created, createToolItem{item: item, invocation: call.Invocation})
		}
	}
	return created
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
		for _, intent := range stepped.Intents() {
			call, tool, err := interaction.ToolCallFromEffect(intent.Effect)
			if err != nil {
				t.Fatal(err)
			}
			if tool && call.Call.Name == "schedules_create" {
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
	entries, err := store.ReadExecutionEntries(ctx, head, 0)
	if err != nil {
		return scoperun.Log{}, err
	}
	history := scoperun.Log{Root: root, Entries: entries}
	return history, history.Validate()
}
