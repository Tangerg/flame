package runtimebinding

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestOneShotFindsItsStartAndAnswersWhoseRepliesWereLost(t *testing.T) {
	configureIntegrationRuntime(t)
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeDelegatedApproval))
	t.Cleanup(provider.Close)
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", "deepseek-chat")
	t.Setenv("FLAME_BASEURL", provider.URL)
	workspace := disttest.TempDirectory(t)
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	var starts, answers atomic.Int32
	remote.Endpoint = loseReplies(t, remote.Endpoint, func(request *http.Request) bool {
		switch request.Header.Get("X-Method") {
		case "runs.start":
			starts.Add(1)
			return true
		case "runs.respond":
			answers.Add(1)
			return true
		}
		return false
	})
	connection := connectTestRuntime(t, remote.RemoteConfig)
	policy, err := connection.GetApprovalMode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.SetApprovalMode(t.Context(), protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe, Version: policy.Version}); err != nil {
		t.Fatal(err)
	}
	session, err := connection.CreateSession(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := runworkflow.Execute(ctx, runworkflow.Invocation{
		Runtime: connection, Renderer: new(recoveryRenderer),
		Destination:      authoring.Destination{SessionID: session.ID},
		Options:          authoring.RunOptions{Provider: "deepseek", Model: "deepseek-chat"},
		Input:            []protocol.InputBlock{{Kind: protocol.InputText, Text: runtimefixture.DelegateApprovalProbe}},
		AnswerInterrupts: runworkflow.UnattendedAnswers(true),
	}); err != nil {
		t.Fatal(err)
	}
	if starts.Load() != 1 || answers.Load() != 1 {
		t.Fatalf("lost replies led to %d starts and %d sets of answers, want one of each", starts.Load(), answers.Load())
	}
	if pending := pendingCommands(t, connection); len(pending) != 0 {
		t.Fatalf("commands without a known end = %+v", pending)
	}
	snapshot, err := connection.GetSession(t.Context(), session.ID)
	if err != nil {
		t.Fatal(err)
	}
	root, found := snapshot.LatestRun()
	if !found || root.Status != protocol.RunStatusFinished || root.Outcome.Kind != runoutcome.Completed || len(snapshot.Items.Runs) != 2 || len(snapshot.Interrupts) != 0 {
		t.Fatalf("one-shot did not complete the original tree: %+v", snapshot)
	}
}
