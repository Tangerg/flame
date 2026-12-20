package runtime_test

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	flameruntime "github.com/Tangerg/flame/runtime"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type liveDeepSeekFixture struct {
	ctx               context.Context
	runtime           *flameruntime.Runtime
	workspace         string
	dataDirectory     string
	userHome          string
	configDirectories []string
}

func newLiveDeepSeekFixture(t *testing.T, timeout time.Duration) *liveDeepSeekFixture {
	t.Helper()
	if os.Getenv(liveDeepSeekEnvironment) != "1" {
		t.Skipf("set %s=1 to run paid live DeepSeek E2E", liveDeepSeekEnvironment)
	}
	configDirectory := resolveLiveConfigDirectory(t)
	workspace, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	t.Cleanup(cancel)
	fixture := &liveDeepSeekFixture{
		ctx:               ctx,
		workspace:         workspace,
		dataDirectory:     filepath.Join(disttest.TempDirectory(t), "runtime"),
		userHome:          disttest.TempDirectory(t),
		configDirectories: []string{configDirectory},
	}
	runtime, err := flameruntime.Open(ctx, fixture.config())
	if err != nil {
		t.Fatal(err)
	}
	fixture.runtime = runtime
	t.Cleanup(func() {
		var closeErr error
		for range 3 {
			closeErr = fixture.runtime.Close()
			if closeErr == nil || errors.Is(closeErr, flameruntime.ErrClosed) {
				return
			}
		}
		t.Errorf("close live Runtime: %v", closeErr)
	})
	return fixture
}

type liveCrashState struct {
	SessionID string `json:"sessionId"`
	RunID     string `json:"runId"`
}

func resolveLiveConfigDirectory(t *testing.T) string {
	t.Helper()
	directory := os.Getenv(liveConfigDirectoryEnvironment)
	if directory == "" {
		directory = "config"
	}
	resolved, err := filepath.Abs(directory)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func requiredLiveCrashPath(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" || !filepath.IsAbs(value) {
		t.Fatalf("%s must be a non-empty absolute path", name)
	}
	return filepath.Clean(value)
}

func writeLiveCrashState(t *testing.T, path string, state liveCrashState) {
	t.Helper()
	content, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(temporary, path); err != nil {
		t.Fatal(err)
	}
}

func waitForLiveCrashFile(
	t *testing.T,
	ctx context.Context,
	path string,
	helperDone <-chan error,
) []byte {
	t.Helper()
	for {
		content, err := os.ReadFile(path)
		if err == nil {
			return content
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatalf("waiting for live crash file %s: %v", filepath.Base(path), ctx.Err())
		case err := <-helperDone:
			t.Fatalf("live crash helper exited before publishing %s: %v", filepath.Base(path), err)
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func assertRecoveredShellIncomplete(t *testing.T, runtime *flameruntime.Runtime, ctx context.Context, run protocol.Run) {
	t.Helper()
	limit := 100
	items, err := runtime.ListItems(ctx, protocol.ListItemsRequest{
		SessionKey: run.Key(), RunID: run.ID, IncludeChildren: new(false),
		PageQuery: protocol.PageQuery{Limit: &limit},
	}, protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items.Data {
		if item.Kind == protocol.ItemTool && item.Body.Tool != nil && item.Body.Tool.Name == "shell" {
			if item.State != protocol.ItemFailed {
				t.Fatalf("recovered shell Item = %+v, want incomplete", item)
			}
			return
		}
	}
	t.Fatalf("recovered Run %s has no shell Item", run.ID)
}

func (f *liveDeepSeekFixture) config() flameruntime.Config {
	return flameruntime.Config{
		DataDirectory:        f.dataDirectory,
		DefaultWorkspacePath: f.workspace,
		UserHomePath:         f.userHome,
		ConfigDirectories:    f.configDirectories,
	}
}

func (f *liveDeepSeekFixture) restart(t *testing.T) {
	t.Helper()
	if err := f.runtime.Close(); err != nil {
		t.Fatal(err)
	}
	runtime, err := flameruntime.Open(f.ctx, f.config())
	if err != nil {
		t.Fatal(err)
	}
	f.runtime = runtime
}

func (f *liveDeepSeekFixture) pendingQuestion(
	t *testing.T,
	sessionID, runID string,
	requestMeta protocol.RequestMeta,
) protocol.Request {
	t.Helper()
	interrupts, err := f.runtime.ListRequests(f.ctx, protocol.ListRequestsRequest{RootRunID: runID,
		SessionID: sessionID,
	}, protocol.CallOptions{RequestMeta: requestMeta})
	if err != nil {
		t.Fatal(err)
	}
	if len(interrupts.Data) != 1 || interrupts.Data[0].RootRunID != runID ||
		interrupts.Data[0].Kind != protocol.RequestQuestion || len(interrupts.Data[0].Options.Fields) != 1 || interrupts.Data[0].Options.Fields[0].Kind != protocol.FieldText || !interrupts.Data[0].Answer.Allowed {
		t.Fatalf("pending interrupts = %+v, want one question for Run %s", interrupts.Data, runID)
	}
	return interrupts.Data[0]
}

func (f liveDeepSeekFixture) createSession(t *testing.T, title string) *protocol.SessionInfo {
	t.Helper()
	workspace, err := f.runtime.ResolveWorkspace(f.ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: f.workspace}}, protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := f.runtime.CreateSession(f.ctx, protocol.CreateSessionRequest{
		WorkspaceID: workspace.ID,
		Title:       title,
	}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	return session
}

type liveTurn struct {
	finalText      string
	compactionSeen bool
	run            *protocol.RunDetail
}

func (f liveDeepSeekFixture) observe(t *testing.T, sessionID string, meta protocol.RequestMeta) (*protocol.SessionInfo, iter.Seq2[protocol.SessionEvent, error]) {
	t.Helper()
	ctx, stop := context.WithCancel(f.ctx)
	t.Cleanup(stop)
	start, events, err := f.runtime.WatchSession(ctx, protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: sessionID}, Previews: new(false)}, protocol.SubscriptionOptions{RequestMeta: meta})
	if err != nil {
		t.Fatal(err)
	}
	return &start.View.Info, events
}

func liveTarget(info *protocol.SessionInfo) protocol.StartTarget {
	return protocol.StartTarget{Kind: protocol.StartExisting, SessionID: info.ID, HistoryID: info.HistoryID, Condition: info.Current.Start.Condition.Token}
}

func liveBoundary(t *testing.T, events iter.Seq2[protocol.SessionEvent, error], runID string, waiting bool) *protocol.ViewChange {
	t.Helper()
	for event, err := range events {
		if err != nil {
			t.Fatal(err)
		}
		if event.Reset != nil {
			t.Fatalf("unexpected reset: %+v", event.Reset)
		}
		if change := event.Change; change != nil && change.Info != nil {
			current := change.Info.Current
			if active := current.Active; waiting && active != nil && active.ID == runID && active.Status == protocol.RunStatusWaiting {
				return change
			}
			if last := current.Latest; last != nil && last.ID == runID && last.Status == protocol.RunStatusFinished {
				return change
			}
		}
	}
	t.Fatalf("session watch ended before %s settled", runID)
	return nil
}

func (f liveDeepSeekFixture) runTurn(t *testing.T, sessionID, prompt string) liveTurn {
	t.Helper()
	info, events := f.observe(t, sessionID, protocol.RequestMeta{})
	started, err := f.runtime.StartRun(f.ctx, protocol.StartRunRequest{
		Target: liveTarget(info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: prompt}},
	}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	change := liveBoundary(t, events, started.RunID, false)
	compactionSeen := slices.ContainsFunc(change.Items, func(item protocol.Item) bool {
		return item.RunID == started.RunID && item.Kind == protocol.ItemCompaction
	})
	run := f.getCompletedRun(t, sessionID, started.RunID)
	if last := change.Info.Current.Latest; last.Outcome == nil || last.Outcome.Kind != run.Run.Outcome.Kind || !last.FinishedAt.Equal(run.Run.FinishedAt) {
		t.Fatalf("session boundary disagrees with completed run: %+v, %+v", last, run.Run)
	}
	return liveTurn{finalText: f.finalAnswer(t, run.Run), compactionSeen: compactionSeen, run: run}
}

func (f liveDeepSeekFixture) runTarget(t *testing.T, sessionID, runID string) protocol.GetRunRequest {
	t.Helper()
	info, err := f.runtime.GetSession(f.ctx, protocol.GetSessionRequest{SessionID: sessionID}, protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return protocol.GetRunRequest{SessionKey: info.Key(), RunID: runID}
}

func (f liveDeepSeekFixture) getCompletedRun(t *testing.T, sessionID, runID string) *protocol.RunDetail {
	t.Helper()
	run, err := f.runtime.GetRun(f.ctx, f.runTarget(t, sessionID, runID), protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if run.Run.Status != protocol.RunStatusFinished || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run %s = %+v, want completed", runID, run)
	}
	return run
}

func (f liveDeepSeekFixture) finalAnswer(t *testing.T, run protocol.Run) string {
	t.Helper()
	limit := 100
	items, err := f.runtime.ListItems(f.ctx, protocol.ListItemsRequest{
		SessionKey: run.Key(), RunID: run.ID, IncludeChildren: new(false), Order: protocol.ItemOrderAsc,
		PageQuery: protocol.PageQuery{Limit: &limit},
	}, protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for index := len(items.Data) - 1; index >= 0; index-- {
		item := items.Data[index]
		if item.Kind != protocol.ItemAssistant || item.Body.Phase != protocol.MessagePhaseFinalAnswer {
			continue
		}
		var text strings.Builder
		for _, block := range item.Body.Blocks {
			if block.Kind == protocol.BlockText {
				text.WriteString(block.Text)
			}
		}
		return text.String()
	}
	t.Fatalf("Run %s has no final assistant message", run.ID)
	return ""
}

func assertDeepSeekRun(t *testing.T, run *protocol.RunDetail) {
	t.Helper()
	if run.Run.Model.Provider != "deepseek" || run.Run.Model.Model == "" || run.Usage.Cost == nil || run.Usage.Cost.Currency != "USD" {
		t.Fatalf("Run did not use metered DeepSeek: %+v", run)
	}
	cost, err := strconv.ParseFloat(run.Usage.Cost.Amount, 64)
	if err != nil || cost <= 0 {
		t.Fatalf("missing DeepSeek cost: %+v", run.Usage)
	}
}

func fixtureScheduleRunRequest(t *testing.T, fixture *liveDeepSeekFixture, id string) protocol.CallPluginRequest {
	t.Helper()
	providers, err := fixture.runtime.ListPluginProviders(fixture.ctx, protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	installations, err := fixture.runtime.ListPlugins(fixture.ctx, protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := plugincontract.ParseCapability([]byte(testsupport.SchedulesCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal(testsupport.SchedulesRunNowV2Input{Id: id})
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range providers.Data {
		if provider.Role != "schedules" {
			continue
		}
		for _, installation := range installations.Data {
			if installation.ID == provider.InstallationID {
				return protocol.CallPluginRequest{
					Route: protocol.PluginCallRoute{
						InstallationID: installation.ID,
						Digest:         installation.Selected.Digest,
						Contribution:   provider.Contribution,
						Contract:       string(contracts.Identity().Bytes()),
						Method:         testsupport.SchedulesRunNowV2Method,
						Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.ID},
					},
					Input: string(input),
				}
			}
		}
	}
	t.Fatal("selected schedules contribution unavailable")
	return protocol.CallPluginRequest{}
}

func fixtureScheduleRun(fixture *liveDeepSeekFixture, request protocol.CallPluginRequest, options protocol.PluginCallOptions) (*testsupport.SchedulesRunNowV2Output, error) {
	reply, err := fixture.runtime.CallPlugin(fixture.ctx, request, options)
	if err != nil {
		return nil, err
	}
	if reply.Failure != nil {
		return nil, &frame.Refusal{Code: reply.Failure.Code, Message: reply.Failure.Message}
	}
	var value testsupport.SchedulesRunNowV2Output
	if err := json.Unmarshal([]byte(reply.Output), &value, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	return &value, nil
}

func fixtureScheduleCreateRequest(t *testing.T, fixture *liveDeepSeekFixture, draft testsupport.SchedulesCreateV2Input) protocol.CallPluginRequest {
	t.Helper()
	request := fixtureScheduleRunRequest(t, fixture, "")
	input, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	request.Route.Method, request.Input = testsupport.SchedulesCreateV2Method, string(input)
	return request
}

func fixtureScheduleCreate(fixture *liveDeepSeekFixture, request protocol.CallPluginRequest) (*testsupport.SchedulesCreateV2Output, error) {
	reply, err := fixture.runtime.CallPlugin(fixture.ctx, request, protocol.PluginCallOptions{IdempotencyKey: "live-deepseek-create-schedule"})
	if err != nil {
		return nil, err
	}
	if reply.Failure != nil {
		return nil, &frame.Refusal{Code: reply.Failure.Code, Message: reply.Failure.Message}
	}
	var value testsupport.SchedulesCreateV2Output
	if err := json.Unmarshal([]byte(reply.Output), &value, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	return &value, nil
}

func liveScheduleRevision(t *testing.T, value framevalue.Number) uint64 {
	t.Helper()
	var revision uint64
	if err := framevalue.DecodeValue([]byte(value.String()), &revision, "schedule revision"); err != nil {
		t.Fatal(err)
	}
	return revision
}

func liveScheduleTime(t *testing.T, value string) time.Time {
	t.Helper()
	instant, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatal(err)
	}
	return instant
}
