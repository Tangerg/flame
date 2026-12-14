package bootstrap

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestReviewExecutableCLIIdentityConflictPreservesOriginalReceipt(t *testing.T) {
	runtime := poMCPOpen(t, testRuntimeConfig(t))
	installed := poMCPActivate(runtime, reviewExamplePackage(t))
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "reviews"}
	runtime.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	initial := readReview(runtime, installed)
	resolved := initial
	resolved.Revision, resolved.Status = 2, "resolved"
	opened := initial
	opened.Revision, opened.Status = 3, "open"
	original := reviewOutcome{Type: "updated", Review: &resolved}
	advanced := reviewOutcome{Type: "updated", Review: &opened}
	invoke, closeCLI := reviewCLIInvocation(t, runtime)
	defer closeCLI()
	call := func(key string, request protocol.CallPluginRequest) ([]byte, []byte, error) {
		t.Helper()
		return invoke("plugins", "call", "--request", generatedJSON(t, request).String(), "--command-id", key)
	}
	success := func(key string, input protocol.CallPluginRequest, want reviewOutcome) {
		t.Helper()
		output, stderr, err := call(key, input)
		if err != nil {
			t.Fatalf("CLI rejected an original binding: stdout=%s stderr=%s error=%v", output, stderr, err)
		}
		assertReviewCLIReply(t, output, want)
	}
	const key = "cli_ffffffffffffffffffffffffffffffff"
	first := reviewRequest(t, installed, reviewUpdateMethod, resolveReview)
	next := reviewRequest(t, installed, reviewUpdateMethod, `{"id":"example-review","expectedRevision":2,"status":"open"}`)
	keyless := runtime.invoke(delivery.PluginsCall, first, "")
	if keyless.Value != nil || !errors.Is(keyless.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("plugin command without its caller identity: %+v", keyless)
	}
	if got := readReview(runtime, installed); got != initial {
		t.Fatalf("keyless command changed the private review: %+v", got)
	}
	success(key, first, original)
	output, stderr, err := call(key, next)
	if err == nil || len(output) != 0 || !strings.Contains(string(stderr), protocol.ErrIdempotencyConflict.Error()) || strings.Contains(string(stderr), protocol.ErrInternalError.Error()) {
		t.Fatalf("changed input reached business execution or uncertainty: stdout=%s stderr=%s error=%v", output, stderr, err)
	}
	refused := runtime.invoke(delivery.PluginsCall, next, key)
	if refused.Value != nil || !errors.Is(refused.Failure, protocol.ErrIdempotencyConflict) || refused.Failure.Problem().Type != protocol.ErrIdempotencyConflict.Error() {
		t.Fatalf("Go and CLI entrances disagree about the original binding: %+v", refused)
	}
	if got := readReview(runtime, installed); got != resolved {
		t.Fatalf("identity conflict changed the private review: %+v", got)
	}
	success("cli_00000000000000000000000000000000", next, advanced)
	success(key, first, original)
	recovered := pluginOutput[reviewOutcome](runtime, first, key)
	if recovered.Type != original.Type || recovered.Review == nil || *recovered.Review != resolved {
		t.Fatalf("Go replay changed the original receipt: %+v", recovered)
	}
	if got := readReview(runtime, installed); got != opened {
		t.Fatalf("receipt recovery changed the current review: %+v", got)
	}
}
