package runtimebinding

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type lostOpeningAcknowledgements struct {
	*Connection
	clock    time.Time
	advance  time.Duration
	starts   []authoring.StartRun
	resumes  []conversation.RespondRun
	queries  []protocol.GetCommandRequest
	receipts []protocol.CommandLookup
}

func (r *lostOpeningAcknowledgements) StartRun(ctx context.Context, command authoring.StartRun) (protocol.Started, error) {
	r.starts = append(r.starts, command)
	if _, err := r.Connection.StartRun(ctx, command); err != nil {
		return protocol.Started{}, err
	}
	r.clock = r.clock.Add(r.advance)
	return protocol.Started{}, conversation.ErrDisconnected
}

func (r *lostOpeningAcknowledgements) RespondRun(ctx context.Context, command conversation.RespondRun) (protocol.Responded, error) {
	r.resumes = append(r.resumes, command.Clone())
	if _, err := r.Connection.RespondRun(ctx, command); err != nil {
		return protocol.Responded{}, err
	}
	r.clock = r.clock.Add(r.advance)
	return protocol.Responded{}, conversation.ErrDisconnected
}

func (r *lostOpeningAcknowledgements) GetCommand(ctx context.Context, query protocol.GetCommandRequest) (protocol.CommandLookup, error) {
	r.queries = append(r.queries, query)
	receipt, err := r.Connection.GetCommand(ctx, query)
	if err == nil && receipt.State == "accepted" {
		r.receipts = append(r.receipts, receipt)
	}
	return receipt, err
}

func TestOneShotQueriesAcceptedStartAndResumeAfterDeliveryExpiry(t *testing.T) {
	configureIntegrationRuntime(t)
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeDelegatedApproval))
	t.Cleanup(provider.Close)
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", "deepseek-chat")
	t.Setenv("FLAME_BASEURL", provider.URL)
	connection := openIntegrationRuntime(t, disttest.TempDirectory(t))
	reviewedPolicy, policyErr := connection.GetApprovalMode(t.Context())
	if policyErr != nil {
		t.Fatal(policyErr)
	}
	if _, err := connection.SetApprovalMode(t.Context(), protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe, Version: reviewedPolicy.Version}); err != nil {
		t.Fatal(err)
	}
	session, err := connection.CreateSession(t.Context(), disttest.TempDirectory(t))
	if err != nil {
		t.Fatal(err)
	}
	capabilities := connection.Discovery().ServerCapabilities
	runtime := &lostOpeningAcknowledgements{Connection: connection, clock: time.Now(), advance: time.Duration(capabilities.Limits.ReceiptMs+1) * time.Millisecond}
	policy, err := mutation.NewReplayPolicy(capabilities, func() time.Time { return runtime.clock })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	command := authoring.RunStartParameters{CommandID: mutation.NewCommandID(), SessionID: session.ID, Options: authoring.RunOptions{Provider: "deepseek", Model: "deepseek-chat"}}
	if err := runworkflow.Execute(ctx, runworkflow.Invocation{
		Runtime: runtime, Renderer: new(recoveryRenderer), ReplayPolicy: policy, Start: command, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: runtimefixture.DelegateApprovalProbe}},
		AnswerInterrupts: runworkflow.UnattendedAnswers(true),
	}); err != nil {
		t.Fatal(err)
	}
	if len(runtime.starts) != 1 || len(runtime.resumes) != 1 || len(runtime.queries) != 2 || len(runtime.receipts) != 2 {
		t.Fatalf("acceptance recovery redelivered a command: starts=%+v resumes=%+v queries=%+v receipts=%+v", runtime.starts, runtime.resumes, runtime.queries, runtime.receipts)
	}
	if runtime.queries[0].Key != string(command.CommandID) || runtime.queries[1].Key != string(runtime.resumes[0].CommandID) {
		t.Fatalf("lookup changed original identities: %+v", runtime.queries)
	}
	started, responded := runtime.receipts[0], runtime.receipts[1]
	firstSession, firstRoot, userItem, err := started.RunReferences(capabilities.Scope, "runs.start", runtime.queries[0].Key)
	if err != nil {
		t.Fatal(err)
	}
	secondSession, secondRoot, extraItem, err := responded.RunReferences(capabilities.Scope, "runs.respond", runtime.queries[1].Key)
	if err != nil || firstSession != session.ID || firstSession != secondSession || firstRoot != secondRoot || userItem == "" || extraItem != "" {
		t.Fatalf("incorrect command evidence: start=%+v respond=%+v err=%v", started, responded, err)
	}
	snapshot, err := connection.GetSession(t.Context(), session.ID)
	if err != nil {
		t.Fatal(err)
	}
	root, found := snapshot.LatestRun()
	if !found || root.ID != firstRoot || root.Status != protocol.RunStatusFinished || root.Outcome.Status != runoutcome.Completed || len(snapshot.Runs) != 2 || len(snapshot.Interrupts) != 0 {
		t.Fatalf("cold recovery did not complete the original tree: %+v", snapshot)
	}
}
