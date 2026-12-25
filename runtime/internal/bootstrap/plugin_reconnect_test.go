package bootstrap

import (
	"context"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

// Nobody canceled the call, so the model has to learn why it got no result.
func TestReconnectEndsACallThatKeepsItsPluginRunning(t *testing.T) {
	f := openCallingRuntime(t, approval.ModeYolo)
	entered := make(chan struct{})
	server := f.installTool(testsupport.Must(pluginsdk.NewQueryTool(fixtureTool, func(ctx context.Context, _ valueInput) (string, error) {
		close(entered)
		<-ctx.Done()
		return "", ctx.Err()
	})), nil)
	run := f.start()
	waitForSignal(t, entered, "the installed tool")

	f.must(delivery.MCPServersReconnect, f.serverTarget(server), fixtureCommandKey("reconnect"))
	f.waitServerState(t.Context(), server, protocol.MCPServerReady)
	if outcome := run.outcome(); outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run = %s", generatedJSON(t, outcome))
	}
	call := run.lastCall()
	if evidence := generatedJSON(t, call.Body).String(); call.State != protocol.ItemFailed || !strings.Contains(evidence, "cannot run right now: it was restarted during the call") {
		t.Fatalf("Tool call = %s %s", call.State, evidence)
	}
}
