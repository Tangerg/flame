package bootstrap

import (
	"bufio"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestProtocolLifecycleSurvivesColdRestart(t *testing.T) {
	fixture := newProtocolLifecycleFixture(t)
	digest := strings.Repeat("1", 64)
	actor, err := operation.NewActor("00000000-0000-0000-0000-000000000001", digest, digest, "steer")
	if err != nil {
		t.Fatal(err)
	}
	question := fixture.startAndPark(operation.WithActor(fixture.ctx, actor))
	fixture.resumeAndCancel(question)
	if err := fixture.host.Close(); err != nil {
		t.Fatalf("close before restart: %v", err)
	}
	fixture.assertColdState()
}

func TestAssemblyPreservesParkedQuestionAcrossCrashLikeRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	parked := crashParkedProtocolRuntime(t)

	model := newLifecycleModel()
	model.calls.Store(1)
	restartedHost, restartedAPI, stores := openProtocolRuntime(t, model)
	fixture := &protocolLifecycleFixture{
		t: t, home: home, ctx: t.Context(), model: model,
		host: restartedHost, api: restartedAPI, stores: stores,
		started: parked.Started, sessionID: parked.SessionID,
	}
	restarted, err := restartedAPI.query[*protocol.RunDetail](fixture.ctx, "runs.get", getRunRequest(t, restartedAPI, fixture.started.RunID))
	if err != nil {
		t.Fatalf("runs.get after crash-like restart: %v", err)
	}
	pending, err := restartedAPI.query[*protocol.Page[protocol.Request]](fixture.ctx, "requests.list", protocol.ListRequestsRequest{
		RootRunID: fixture.started.RunID,
	})
	if err != nil {
		t.Fatalf("interrupt.list after crash-like restart: %v", err)
	}
	if restarted.Run.Status != protocol.RunStatusWaiting || restarted.Run.Outcome != nil ||
		len(pending.Data) != 1 {
		t.Fatalf("restarted waiting boundary = run %+v, interrupts %+v", restarted, pending.Data)
	}
	fixture.resumeAndCancel(pending.Data[0])
}

type parkedProtocolMarker struct {
	SessionID string            `json:"sessionId"`
	Started   *protocol.Started `json:"started"`
}

const parkedProtocolPrefix = "FLAME_PROTOCOL_PARKED "

func TestParkedProtocolCrashProcess(t *testing.T) {
	if os.Getenv("FLAME_TEST_PARKED_PROTOCOL_CRASH") != "1" {
		return
	}
	home := os.Getenv("FLAME_HOME")
	model := newLifecycleModel()
	host, api, stores := openProtocolRuntime(t, model)
	fixture := &protocolLifecycleFixture{
		t: t, home: home, ctx: t.Context(), model: model,
		host: host, api: api, stores: stores,
	}
	fixture.startAndPark(fixture.ctx)
	marker, err := json.Marshal(parkedProtocolMarker{SessionID: fixture.sessionID, Started: fixture.started})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintln(os.Stdout, parkedProtocolPrefix+string(marker)); err != nil {
		t.Fatal(err)
	}
	_, err = bufio.NewReader(os.Stdin).ReadByte()
	t.Fatalf("crash fixture returned before the parent killed it: %v", err)
}

func crashParkedProtocolRuntime(t *testing.T) parkedProtocolMarker {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestParkedProtocolCrashProcess$")
	command.Env = testsupport.CrashHelperEnvironment(t, "FLAME_TEST_PARKED_PROTOCOL_CRASH=1")
	command.Stderr = os.Stderr
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	t.Cleanup(func() {
		if !waited {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	})
	type readiness struct {
		marker parkedProtocolMarker
		err    error
	}
	ready := make(chan readiness, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if value, found := strings.CutPrefix(scanner.Text(), parkedProtocolPrefix); found {
				var marker parkedProtocolMarker
				err := json.Unmarshal([]byte(value), &marker)
				ready <- readiness{marker, err}
				return
			}
		}
		ready <- readiness{err: errors.Join(errors.New("process exited before the durable parked marker"), scanner.Err())}
	}()
	var marker parkedProtocolMarker
	select {
	case value := <-ready:
		if value.err != nil {
			t.Fatal(value.err)
		}
		marker = value.marker
	case <-ctx.Done():
		t.Fatalf("wait for original parked Runtime: %v", ctx.Err())
	}
	if marker.Started == nil || marker.Started.RunID == "" || marker.SessionID == "" {
		t.Fatal("crash process omitted the original run identity")
	}
	if err := command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	var killed *exec.ExitError
	err = command.Wait()
	waited = true
	if !errors.As(err, &killed) || killed.ExitCode() != -1 {
		t.Fatalf("original Runtime was not terminated by the operating system: %v", err)
	}
	return marker
}

type protocolLifecycleFixture struct {
	t           *testing.T
	home        string
	ctx         context.Context
	model       *lifecycleModel
	host        *Instance
	api         *protocolFixture
	stores      *persistence.Bundle
	sessionID   string
	steerItemID string
	started     *protocol.Started
}

func newProtocolLifecycleFixture(t *testing.T) *protocolLifecycleFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	host, api, stores := openProtocolRuntime(t, model)
	ctx := t.Context()
	return &protocolLifecycleFixture{
		t: t, home: home, ctx: ctx, model: model, host: host, api: api, stores: stores,
	}
}

func (p *protocolLifecycleFixture) startAndPark(steerContext context.Context) protocol.Request {
	p.t.Helper()
	session, err := p.api.command[*protocol.SessionInfo](p.ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(p.t, p.api, p.home), Title: "protocol lifecycle",
	}})
	if err != nil {
		p.t.Fatalf("sessions.create: %v", err)
	}
	p.sessionID = session.ID
	started, startEvents, err := p.api.startObserved(p.ctx, session.ID, []protocol.InputBlock{{
		Kind: protocol.InputText,
		Text: "Start the lifecycle check.",
	}}, nil)
	if err != nil {
		p.t.Fatalf("runs.start: %v", err)
	}
	p.started = started
	if started.RunID == "" || started.SessionKey != session.Key() || started.Delivery.UserItemID != started.UserItemID || started.UserItemID == "" {
		p.t.Fatalf("runs.start returned incomplete identity: %+v", started)
	}
	waitForSignal(p.t, p.model.firstCallStarted, "the first model call")
	p.requireCatalogStatus(p.api, protocol.SessionStatusRunning)

	commandEndpoint := p.host.Endpoint()
	options := protocol.CommandOptions{IdempotencyNamespace: commandEndpoint.Scope(steerContext), IdempotencyKey: "protocol-lifecycle-steer"}

	steer := steerRequest(p.t, steerContext, p.api, session.Key(), started.RunID, []protocol.InputBlock{{Kind: protocol.InputText, Text: protocolLifecycleSteeringText}})
	steered := commandEndpoint.Invoke(steerContext, delivery.RunsSteer, steer, options)
	if steered.Failure != nil || steered.Value.(*protocol.Delivery).UserItemID == "" {
		p.t.Fatalf("steer acknowledgement=%+v,%v", steered.Value, steered.Failure)
	}
	receipt := recordedCommand[protocol.Delivery](p.t, steerContext, commandEndpoint, delivery.RunsSteer, options.IdempotencyKey)
	if !reflect.DeepEqual(receipt, *steered.Value.(*protocol.Delivery)) {
		p.t.Fatalf("steer receipt=%+v, ack=%+v", receipt, steered.Value)
	}
	if actor, granted := operation.ActorFrom(steerContext); granted {
		query := protocol.GetCommandRequest{Key: options.IdempotencyKey}
		lookup := func(ctx context.Context) *protocol.CommandLookup {
			p.t.Helper()
			evidence, err := commandEndpoint.Call[protocol.GetCommandRequest, *protocol.CommandLookup](ctx, delivery.CommandsGet, query, protocol.CommandOptions{})
			if err != nil {
				p.t.Fatal(err)
			}
			return evidence
		}
		if evidence := lookup(steerContext); evidence.State != "accepted" || evidence.Receipt == nil || evidence.Receipt.Key != query.Key {
			p.t.Fatalf("original delegate cannot verify the steer: %+v", evidence)
		}
		other, err := operation.NewActor(actor.InstallationID().String(), actor.Release().String(), actor.Authority().String(), "sibling")
		if err != nil {
			p.t.Fatal(err)
		}
		if lookup(p.ctx).State != "absent" || lookup(operation.WithActor(p.ctx, other)).State != "absent" {
			p.t.Fatal("a different principal read the original delegate's command")
		}
	}
	p.steerItemID = receipt.UserItemID
	close(p.model.releaseFirstCall)
	awaitBoundary(p.t, startEvents, "waiting segment")

	waiting, err := p.api.query[*protocol.RunDetail](p.ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		p.t.Fatalf("runs.get waiting run: %v", err)
	}
	if waiting.Run.Status != protocol.RunStatusWaiting || waiting.Run.Outcome != nil || waiting.Run.Actions.Steer.Allowed || !waiting.Run.Actions.Respond.Allowed {
		p.t.Fatalf("waiting run = %+v, want waiting without outcome or active segment", waiting)
	}
	p.requireCatalogStatus(p.api, protocol.SessionStatusWaiting)
	pending, err := p.api.query[*protocol.Page[protocol.Request]](p.ctx, "requests.list", protocol.ListRequestsRequest{
		RootRunID: started.RunID,
	})
	if err != nil {
		p.t.Fatalf("interrupt.list: %v", err)
	}
	if len(pending.Data) != 1 {
		p.t.Fatalf("pending interrupts = %+v, want one complete set with one interrupt", pending.Data)
	}
	question := pending.Data[0]
	if question.RunID != started.RunID || question.Kind != protocol.RequestQuestion {
		p.t.Fatalf("pending interrupt = %+v, want this run's question", question)
	}
	return question
}

func (p *protocolLifecycleFixture) requireCatalogStatus(api *protocolFixture, status protocol.SessionStatus) protocol.SessionCard {
	p.t.Helper()
	page, err := api.query[*protocol.Page[protocol.SessionCard]](p.ctx, "sessions.list", protocol.ListSessionsRequest{IDPrefix: p.sessionID, Activity: status})
	if err != nil {
		p.t.Fatalf("sessions.list for %s: %v", p.sessionID, err)
	}
	if len(page.Data) != 1 || page.Data[0].ID != p.sessionID || page.Data[0].Activity != status {
		p.t.Fatalf("sessions.list for %s = %+v; want status %s", p.sessionID, page.Data, status)
	}
	session := page.Data[0]
	if !session.LastActivityAt.After(session.UpdatedAt) {
		p.t.Fatalf("Session activity %v must include the committed Run after the metadata update %v", session.LastActivityAt, session.UpdatedAt)
	}
	return session
}

func (p *protocolLifecycleFixture) domainFailureDiagnostic(runID string) string {
	if p.stores == nil || p.stores.Runs == nil {
		return "unavailable"
	}
	value, found, err := p.stores.Runs.Run(p.ctx, testsupport.MustRunID(runID))
	if err != nil {
		return "read error: " + err.Error()
	}
	if !found {
		return "missing"
	}
	ending, _ := value.Ending()
	return fmt.Sprintf("%+v", ending)
}

func (p *protocolLifecycleFixture) resumeAndCancel(question protocol.Request) {
	p.t.Helper()
	api := p.api
	resumed, resumeEvents, err := api.respondObserved(p.ctx, replyTo(question, "Yes"))
	if err != nil {
		p.t.Fatalf("runs.respond: %v", err)
	}
	if resumed.RootRunID != p.started.RunID || resumed.Next != protocol.ResponseResuming || len(resumed.Resolutions) != 1 || resumed.Resolutions[0].RequestID != question.ID || resumed.Delivery != nil {
		p.t.Fatalf("runs.respond did not resolve the original question: %+v", resumed)
	}
	select {
	case <-p.model.resumedCallStarted:
	case <-time.After(lifecycleWaitBudget(p.t)):
		p.t.Fatalf("timed out waiting for resumed model call; ending: %s", p.domainFailureDiagnostic(p.started.RunID))
	}
	items, err := api.query[*protocol.Page[protocol.Item]](p.ctx, "items.list", protocol.ListItemsRequest{SessionKey: p.started.SessionKey, RunID: p.started.RunID, Order: protocol.ItemOrderAsc})
	if err != nil {
		p.t.Fatalf("items.list after accepted answer: %v", err)
	}
	var accepted bool
	for _, item := range items.Data {
		if item.Kind == protocol.ItemQuestion && item.ID == question.ItemID && reflect.DeepEqual(item.Body.Decisions, resumed.Resolutions) && reflect.DeepEqual(item.Body.Decisions[0].Values, replyTo(question, "Yes").Answers[0].Values) {
			accepted = true
		}
	}
	if !accepted {
		p.t.Fatalf("items after accepted answer = %+v, want durable Question answers", items.Data)
	}

	type cancelResult struct {
		response *protocol.Cancellation
		err      error
	}
	stop := cancelRequest(p.t, api, p.started.RunID, "conformance smoke complete")
	cancelDone := make(chan cancelResult, 1)
	go func() {
		response, cancelErr := api.command[*protocol.Cancellation](p.ctx, "runs.cancel", stop)
		cancelDone <- cancelResult{response: response, err: cancelErr}
	}()
	settlementDelay := time.NewTimer(50 * time.Millisecond)
	<-settlementDelay.C
	close(p.model.releaseResumedCall)
	cancelCall := <-cancelDone
	canceled, err := cancelCall.response, cancelCall.err
	if err != nil {
		p.t.Fatalf("runs.cancel: %v", err)
	}
	if canceled.State != protocol.CancellationAlreadyEnded ||
		canceled.RunID != p.started.RunID ||
		canceled.Outcome == nil ||
		canceled.Outcome.Kind != runoutcome.Canceled {
		p.t.Fatalf("runs.cancel result = %+v, want finished(canceled) root", canceled)
	}
	awaitBoundary(p.t, resumeEvents, "canceled segment")
	p.requireCatalogStatus(api, protocol.SessionStatusIdle)
}

func (p *protocolLifecycleFixture) assertColdState() {
	p.t.Helper()
	_, restartedAPI, _ := openProtocolRuntime(p.t, newReplyStub("unused"))
	recovered, err := restartedAPI.query[*protocol.RunDetail](p.ctx, "runs.get", getRunRequest(p.t, restartedAPI, p.started.RunID))
	if err != nil {
		p.t.Fatalf("runs.get after restart: %v", err)
	}
	if recovered.Run.Status != protocol.RunStatusFinished ||
		recovered.Run.Outcome == nil ||
		recovered.Run.Outcome.Kind != runoutcome.Canceled ||
		recovered.Run.Actions.Cancel.Allowed || recovered.Run.Actions.Steer.Allowed || recovered.Run.Actions.Respond.Allowed {
		p.t.Fatalf("cold run = %+v, want finished(canceled) with closed actions", recovered)
	}
	catalog := p.requireCatalogStatus(restartedAPI, protocol.SessionStatusIdle)
	if last := catalog.LastRootOutcome; last == nil || catalog.LastRootID != recovered.Run.ID ||
		last.Kind != runoutcome.Canceled || !catalog.LastActivityAt.Equal(recovered.Run.FinishedAt) {
		p.t.Fatalf("cold Session outcome = %+v, want the recovered Run outcome", last)
	}
	items, err := restartedAPI.query[*protocol.Page[protocol.Item]](p.ctx, "items.list", protocol.ListItemsRequest{
		SessionKey: p.started.SessionKey, Order: protocol.ItemOrderAsc,
	})
	if err != nil {
		p.t.Fatalf("items.list after restart: %v", err)
	}
	if !hasUserText(items.Data, "Start the lifecycle check.") {
		p.t.Fatal("cold items do not contain the opening user message")
	}
	if !hasUserText(items.Data, protocolLifecycleSteeringText) {
		p.t.Fatal("cold items do not contain the structured steering message")
	}
	snapshot, err := restartedAPI.query[*protocol.SessionView](p.ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: p.sessionID})
	if err != nil || len(snapshot.Inputs.Data) != 0 {
		p.t.Fatalf("applied input retained a pending steer projection: %+v, %v", snapshot, err)
	}
	if last := snapshot.Info.LastRootOutcome; last == nil || snapshot.Info.LastRootID != catalog.LastRootID || !reflect.DeepEqual(last, catalog.LastRootOutcome) {
		p.t.Fatalf("cold Session snapshot outcome = %+v, want %+v", last, catalog.LastRootOutcome)
	}
	applied := false
	for _, item := range snapshot.Items.Data {
		if item.ID == p.steerItemID && item.Kind == protocol.ItemUser && item.RunID == p.started.RunID && item.Body.Delivery != nil && item.Body.Delivery.Origin == protocol.DeliverySteer {
			applied = true
		}
	}
	if !applied {
		p.t.Fatal("cold Steer origin lost its exact committed User Item")
	}
}

const protocolLifecycleSteeringText = "Keep the resumed answer concise."

func hasUserText(items []protocol.Item, want string) bool {
	for _, item := range items {
		if item.Kind != protocol.ItemUser {
			continue
		}
		for _, block := range item.Body.Blocks {
			if block.Kind == protocol.BlockText && block.Text == want {
				return true
			}
		}
	}
	return false
}
