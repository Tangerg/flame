package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"path/filepath"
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
	opening         chan protocol.StartRunResponse
	dropped         atomic.Bool
	allowRecovery   atomic.Bool
	startsAfterLoss atomic.Int32
}

func newLostOpeningFault() *lostOpeningFault {
	return &lostOpeningFault{opening: make(chan protocol.StartRunResponse, 1)}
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
			forward := emit
			emit = func(ctx context.Context, part framevalue.JSON) error {
				var opening struct {
					Acknowledgement *protocol.StartRunResponse `json:"acknowledgement"`
				}
				if err := json.Unmarshal(part.Bytes(), &opening); err != nil {
					return err
				}
				if opening.Acknowledgement != nil && f.dropped.CompareAndSwap(false, true) {
					f.opening <- *opening.Acknowledgement
					return io.ErrClosedPipe
				}
				return forward(ctx, part)
			}
		case delivery.RunsGetAcceptance:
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
	if err := host.bindEndpoint(api, cfg.stores.Idempotency, cfg.stores.ValidateDirectory); err != nil {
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

func schedulesWithLostOpening(t *testing.T, cfg assemblyConfig) (*poMCPRuntime, <-chan protocol.StartRunResponse) {
	t.Helper()
	fault := newLostOpeningFault()
	fault.allowRecovery.Store(true)
	return poMCPOpenWithHostFault(t, cfg, fault.wrap), fault.opening
}

func TestSchedulesReconcilesLostCoreOpeningBeforePrivateAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r, opening := schedulesWithLostOpening(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	ready := scheduleToolsReady
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Background recovery"}, "create-project").(*protocol.Project)
	activity := func() *protocol.ProjectBackgroundActivity {
		t.Helper()
		return r.must(delivery.ProjectsGetBackground, protocol.GetProjectRequest{ProjectID: project.ID}, "").(*protocol.ProjectBackgroundActivity)
	}
	policy := activity().Policy
	policy.MaxDailyRuns = 1
	policy = *r.must(delivery.ProjectsSetBackground, protocol.SetProjectBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, "limit-project").(*protocol.ProjectBackgroundPolicy)
	r.poMCPTools(server, ready)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, ProjectId: &project.ID, Title: "original", Instructions: "captured input", Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath}), "create")
	request := scheduleRunRequest(r, saved.Id)
	lost := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: "lost-core", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if lost.Failure == nil {
		t.Fatal("lost Core acknowledgement became private success")
	}
	var accepted protocol.StartRunResponse
	select {
	case accepted = <-opening:
	default:
		t.Fatalf("dispatch returned without witnessing a committed Core opening: %v", lost.Failure)
	}
	current := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: accepted.RunID}, "").(*protocol.RunRef)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable")
	if state := activity(); state.Admitted != 1 || len(state.Recent) != 1 || state.Recent[0].RunID != accepted.RunID || current.SessionID != state.Recent[0].SessionID {
		t.Fatalf("the uncertain response lost the admitted Project event: %+v", state)
	}
	policy.Paused = true
	r.must(delivery.ProjectsSetBackground, protocol.SetProjectBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, "pause-project")
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.SessionsDelete, protocol.DeleteSessionRequest{SessionID: current.SessionID}, "retire-accepted-material")
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "reenable")
	r.poMCPTools(server, ready)
	replay := readScheduleRun(r, request, "lost-core")
	if replay.SessionId != current.SessionID || replay.RunId != accepted.RunID {
		t.Fatalf("retired Core acceptance opened another Run: %+v", replay)
	}
	state := activity()
	if !state.Policy.Paused || state.Admitted != 1 || state.Active != 0 || len(state.Recent) != 1 || state.Recent[0].Status != "retired" {
		t.Fatalf("restart lost the original event, usage or released capacity: %+v", state)
	}
	policy = state.Policy
	policy.Paused = false
	r.must(delivery.ProjectsSetBackground, protocol.SetProjectBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, "unpause-project")
	refused := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: "exceeds-project-budget", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if refused.Failure == nil && refused.Value.(*protocol.CallPluginResponse).Failure == nil {
		t.Fatal("a new event exceeded the Project's daily admission limit")
	}
	page := readSchedulePage(r, protocol.PageQuery{})
	if len(page.Data) != 1 || generatedInteger(t, page.Data[0].Revision) != generatedInteger(t, saved.Revision)+1 {
		t.Fatalf("private acknowledgement did not advance exactly once: %+v", page.Data)
	}
	sessions := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.Session])
	if len(sessions.Data) != 0 {
		t.Fatalf("retired material was recreated: %+v", sessions.Data)
	}
}
