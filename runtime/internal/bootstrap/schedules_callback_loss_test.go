package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Wait for the first committed opening so a refused start under a paused
// Project can be retried before its acknowledgement is lost.
type lostOpeningFault struct {
	opening         chan protocol.Started
	dropped         atomic.Bool
	allowRecovery   atomic.Bool
	startsAfterLoss atomic.Int32
}

func newLostOpeningFault() *lostOpeningFault {
	return &lostOpeningFault{opening: make(chan protocol.Started, 1)}
}

// wrap loses the acknowledgement of the first committed Run opening a backend
// requests, as a broken channel would after Runtime committed it.
func (f *lostOpeningFault) wrap(next hostEndpoint) hostEndpoint {
	return hostEndpointFunc(func(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
		switch delivery.Name(invocation.Member()) {
		case delivery.RunsStart:
			if f.dropped.Load() {
				f.startsAfterLoss.Add(1)
				break
			}
			value, err := next.InvokeFrame(ctx, invocation, emit)
			if err != nil {
				return value, err
			}
			var opening protocol.Started
			if err := json.Unmarshal(value.Bytes(), &opening); err != nil {
				return framevalue.JSON{}, err
			}
			if f.dropped.CompareAndSwap(false, true) {
				f.opening <- opening
				return framevalue.JSON{}, io.ErrClosedPipe
			}
			return value, nil
		case delivery.CommandsGet:
			if f.dropped.Load() && !f.allowRecovery.Load() {
				return framevalue.JSON{}, errors.New("fixture withholding acceptance")
			}
		}
		return next.InvokeFrame(ctx, invocation, emit)
	})
}

// hostEndpoint is the Runtime endpoint installed backends reach through their
// host units. Faults wrap it to cut a reply the way a broken channel would.
type hostEndpoint interface {
	InvokeFrame(context.Context, frame.Invocation, frame.Send[framevalue.JSON]) (framevalue.JSON, error)
}

type hostEndpointFunc func(context.Context, frame.Invocation, frame.Send[framevalue.JSON]) (framevalue.JSON, error)

func (f hostEndpointFunc) InvokeFrame(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
	return f(ctx, invocation, emit)
}

func poMCPOpenWithHostFault(t *testing.T, cfg assemblyConfig, decorate func(hostEndpoint) hostEndpoint) *poMCPRuntime {
	t.Helper()
	host := assembleTestRuntime(t, cfg)
	r := &poMCPRuntime{t: t, Instance: host}
	t.Cleanup(r.close)
	api, err := pluginProtocolHandler(host, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.bindEndpoint(api.handler, cfg.stores.Idempotency, cfg.stores.ValidateDirectory); err != nil {
		t.Fatal(err)
	}
	r.api = api
	if err := host.application.hostUnits.Publish(decorate(host.Endpoint()), host.application.publishedServices...); err != nil {
		t.Fatal(err)
	}
	if err := host.application.recoverUncertainExecutions(t.Context()); err != nil {
		t.Fatal(err)
	}
	return r
}

func schedulesWithLostOpening(t *testing.T, cfg assemblyConfig) (*poMCPRuntime, <-chan protocol.Started) {
	t.Helper()
	fault := newLostOpeningFault()
	fault.allowRecovery.Store(true)
	return poMCPOpenWithHostFault(t, cfg, fault.wrap), fault.opening
}

func TestSchedulesReconcilesLostCoreOpeningBeforePrivateAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r, opening := schedulesWithLostOpening(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := new(installedServerKey(installed.ID, "schedules"))
	ready := scheduleToolsReady
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Background recovery"}, fixtureCommandKey("create-project")).(*protocol.Project)
	activity := func() *protocol.Background {
		t.Helper()
		return r.must(delivery.ProjectsGetBackground, protocol.GetBackgroundRequest{ProjectID: project.ID}, "").(*protocol.Background)
	}
	policy := activity().Policy
	policy.MaxDailyRuns = 1
	policy = *r.must(delivery.ProjectsSetBackground, protocol.SetBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, fixtureCommandKey("limit-project")).(*protocol.BackgroundPolicy)
	r.poMCPTools(server, ready)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, ProjectId: &project.ID, Title: "original", Instructions: "captured input", Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath}), fixtureCommandKey("create"))
	request := scheduleRunRequest(r, saved.Id)
	lost := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("lost-core")})
	if !errors.Is(lost.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("a start without an answer was decided: %+v, %v", lost.Value, lost.Failure)
	}
	var accepted protocol.Started
	select {
	case accepted = <-opening:
	default:
		t.Fatalf("dispatch returned without witnessing a committed Core opening: %v", lost.Failure)
	}
	current := r.must(delivery.RunsGet, getRunRequest(t, r.api, accepted.RunID), "").(*protocol.RunDetail).Run
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	if state := activity(); state.AdmittedToday != 1 || len(state.Recent.Data) != 1 || state.Recent.Data[0].RunID != accepted.RunID || current.SessionID != state.Recent.Data[0].SessionID {
		t.Fatalf("the uncertain response lost the admitted Project event: %+v", state)
	}
	policy.Paused = true
	r.must(delivery.ProjectsSetBackground, protocol.SetBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, fixtureCommandKey("pause-project"))
	r = reopenPluginRuntime(t, r, &cfg)
	settled := waitForProtocolRunTerminal(t, t.Context(), r.api, accepted.RunID).Run
	r.must(delivery.SessionsDelete, deletionRequest(t, r.api, current.SessionID), "retire-accepted-material")
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable"))
	r.poMCPTools(server, ready)
	replay := readScheduleRun(r, request, fixtureCommandKey("lost-core"))
	if replay.SessionId != current.SessionID || replay.RunId != accepted.RunID {
		t.Fatalf("retired Core acceptance opened another Run: %+v", replay)
	}
	state := activity()
	if !state.Policy.Paused || state.AdmittedToday != 1 || state.Active != 0 || len(state.Recent.Data) != 1 || state.Recent.Data[0].Status != protocol.RunStatusFinished || state.Recent.Data[0].Outcome == nil || !reflect.DeepEqual(state.Recent.Data[0].Outcome, settled.Outcome) {
		t.Fatalf("restart lost the original event, usage or released capacity: %+v", state)
	}
	policy = state.Policy
	policy.Paused = false
	r.must(delivery.ProjectsSetBackground, protocol.SetBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, fixtureCommandKey("unpause-project"))
	refused := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{IdempotencyKey: "exceeds-project-budget"})
	if refused.Failure == nil {
		t.Fatal("a new event exceeded the Project's daily admission limit")
	}
	latest := func() *testsupport.SchedulesListing {
		t.Helper()
		page := readSchedulePage(r)
		if len(page.Rows) != 1 || page.Rows[0].Revision != saved.Revision || page.Rows[0].LatestRun == nil {
			t.Fatalf("the schedule lost its definition or its runs: %+v", page.Rows)
		}
		return page.Rows[0]
	}
	if row := latest(); row.LatestRun.RunId != accepted.RunID || row.LatestRefusal == nil || row.LatestRefusal.Code != protocol.ErrTriggerBlocked.Code() {
		t.Fatalf("the schedule does not show its runs: %+v", row)
	}
	sessions := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard])
	if len(sessions.Data) != 0 {
		t.Fatalf("retired material was recreated: %+v", sessions.Data)
	}

	policy = activity().Policy
	policy.MaxDailyRuns = 2
	r.must(delivery.ProjectsSetBackground, protocol.SetBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, fixtureCommandKey("extend-budget"))
	second := readScheduleRun(r, request, fixtureCommandKey("second-event"))
	waitForProtocolRunTerminal(t, t.Context(), r.api, second.RunId)
	if row := latest(); row.LatestRun.RunId != second.RunId || row.LatestRefusal != nil {
		t.Fatalf("the schedule does not show its newest run: %+v", row)
	}
	read := protocol.GetBackgroundRequest{ProjectID: project.ID, PageQuery: protocol.PageQuery{Limit: new(1)}}
	first := r.must(delivery.ProjectsGetBackground, read, "").(*protocol.Background)
	if first.Recent.NextCursor == "" || len(first.Recent.Data) != 1 || first.AdmittedToday != 2 || first.Active != 0 {
		t.Fatalf("page narrowed the totals or lost its continuation: %+v", first)
	}
	read.Cursor = first.Recent.NextCursor
	next := r.must(delivery.ProjectsGetBackground, read, "").(*protocol.Background)
	if next.Recent.NextCursor != "" || len(next.Recent.Data) != 1 || next.AdmittedToday != 2 || next.Active != 0 || next.Recent.Data[0].RunID == first.Recent.Data[0].RunID {
		t.Fatalf("background page did not advance: %+v", next)
	}
	read.ProjectID = r.must("projects.create", protocol.CreateProjectRequest{Name: "Other"}, fixtureCommandKey("other")).(*protocol.Project).ID
	r.mustFail(delivery.ProjectsGetBackground, read, "", protocol.ErrCursorInvalid)
}
