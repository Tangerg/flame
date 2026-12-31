package bootstrap

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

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
	api := bindTestEndpoint(t, host)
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
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Background recovery"}, fixtureCommandKey("create-project")).(*protocol.Project)
	activity := func() *protocol.Background {
		t.Helper()
		return r.must(delivery.ProjectsGetBackground, protocol.GetBackgroundRequest{ProjectID: project.ID}, "").(*protocol.Background)
	}
	policy := activity().Policy
	policy.MaxDailyRuns = 1
	policy = *r.must(delivery.ProjectsSetBackground, protocol.SetBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, fixtureCommandKey("limit-project")).(*protocol.BackgroundPolicy)
	r.awaitTool(installed.ID, "schedules_list")
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, ProjectId: &project.ID, Title: "original", Instructions: "captured input", Cron: "0 0 1 1 *", TimeZone: "UTC", Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "hostPath", Path: &cfg.defaultWorkspacePath}}), fixtureCommandKey("create"))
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
	awaitRecoveredScheduleRun(r, installed, accepted.RunID)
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

func activateDueSchedule(r *poMCPRuntime, cfg assemblyConfig) (*installedFixture, *testsupport.SchedulesCreateV2Output) {
	t := r.t
	t.Helper()
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.awaitTool(installed.ID, "schedules_list")
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "default"},
		Enabled: true, Title: "Daily review", Instructions: "Review the workspace.", Cron: "0 9 * * *", TimeZone: "UTC",
	}), fixtureCommandKey("save-schedule"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("stop-before-due"))
	db := openScheduleDatabase(t, cfg, installed.ID)
	makeScheduleDue(t, db, saved.Id, time.Now().UTC().Truncate(time.Minute).Add(-time.Minute))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("start-due"))
	r.awaitTool(installed.ID, "schedules_list")
	return installed, saved
}

func TestPausingAScheduleKeepsAnOpeningWhoseReplyWasLost(t *testing.T) {
	cfg := testRuntimeConfig(t)
	// The backend can learn the outcome only after its next activation.
	fault := newLostOpeningFault()
	r := poMCPOpenWithHostFault(t, cfg, fault.wrap)
	installed, saved := activateDueSchedule(r, cfg)
	var started protocol.Started
	select {
	case started = <-fault.opening:
	case <-time.After(10 * time.Second):
		t.Fatal("due occurrence did not reach Runtime")
	}
	key := fixtureCommandKey("pause-after-opening")
	pause := scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{
		Id: saved.Id, ExpectedRevision: saved.Revision, Enabled: new(false),
	})
	r.mustFail(delivery.PluginsCall, pause, key, protocol.ErrDispatchUnconfirmed)
	lookup := func() *protocol.CommandLookup {
		return r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key}, "").(*protocol.CommandLookup)
	}
	if found := lookup(); found.Outcome != protocol.DecisionUnconfirmed || found.Decision != nil {
		t.Fatalf("unresolved pause returned a receipt: %+v", found)
	}
	waitForProtocolRunTerminal(t, t.Context(), r.api, started.RunID)
	r = reopenPluginRuntime(t, r, &cfg)
	awaitRecoveredScheduleRun(r, installed, started.RunID)
	if found := lookup(); found.Outcome != protocol.DecisionDone || found.Decision == nil {
		t.Fatalf("pause did not settle with the recovered Run: %+v", found)
	}
	if page := readSchedulePage(r); len(page.Rows) != 1 || page.Rows[0].NextRunAt != nil || page.Rows[0].Revision == saved.Revision {
		t.Fatalf("recovered pause did not change the schedule: %+v", page)
	}
}

func TestDeletingAScheduleStopsAnOpeningStillOnItsWay(t *testing.T) {
	testScheduleWithdrawal(t, false)
}

func TestDeletionCannotOvertakeAnUnconfirmedPause(t *testing.T) {
	testScheduleWithdrawal(t, true)
}

func testScheduleWithdrawal(t *testing.T, offline bool) {
	t.Helper()
	cfg := testRuntimeConfig(t)
	sent, release, answered := make(chan struct{}), make(chan struct{}), make(chan struct{})
	r := poMCPOpenWithHostFault(t, cfg, func(next hostEndpoint) hostEndpoint {
		return hostEndpointFunc(func(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
			switch delivery.Name(invocation.Member()) {
			case delivery.CommandsRetire:
				if offline {
					return framevalue.JSON{}, io.ErrClosedPipe
				}
			case delivery.RunsStart:
				close(sent)
				defer close(answered)
				select {
				case <-release:
				case <-ctx.Done():
					return framevalue.JSON{}, ctx.Err()
				}
			}
			return next.InvokeFrame(ctx, invocation, emit)
		})
	})
	installed, saved := activateDueSchedule(r, cfg)
	waitForSignal(t, sent, "dispatch of the scheduled opening")
	if offline {
		pause := scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{
			Id: saved.Id, ExpectedRevision: saved.Revision, Enabled: new(false),
		})
		r.mustFail(delivery.PluginsCall, pause, fixtureCommandKey("pause-offline"), protocol.ErrDispatchUnconfirmed)
		paused := readSchedulePage(r).Rows[0]
		refusal := r.pluginRefusal(scheduleDeleteRequest(r, paused.Id, paused.Revision), fixtureCommandKey("delete-while-offline"))
		if refusal.Code != "withdrawal_pending" {
			t.Fatalf("second command overtook the pending pause: %+v", refusal)
		}
	} else {
		r.mustPluginCall(scheduleDeleteRequest(r, saved.Id, saved.Revision), fixtureCommandKey("delete-before-opening"))
	}
	close(release)
	waitForSignal(t, answered, "delayed opening to reach Runtime")
	page := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard])
	if offline {
		if len(page.Data) != 1 {
			t.Fatalf("held opening never reached Runtime: %+v", page.Data)
		}
		card := page.Data[0]
		awaitRecoveredScheduleRun(r, installed, cmp.Or(card.ActiveRootID, card.LastRootID()))
		settled := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: fixtureCommandKey("pause-offline")}, "").(*protocol.CommandLookup)
		if settled.Outcome != protocol.DecisionDone {
			t.Fatalf("confirmed opening did not settle the pause: %+v", settled)
		}
	} else if len(page.Data) != 0 {
		t.Fatalf("the withdrawn opening still created a Session: %+v", page.Data)
	}
}
