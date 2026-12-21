package bootstrap

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestReviewPrivateInvocationConflictMatchesModelToolAndExecutableCLI(t *testing.T) {
	source := reviewRuntimePackage(t, "TestInvocationConflictRuntimeFixture")
	runtime, installed := openReviewRefusalRuntime(t, source)
	request := reviewRequest(t, installed, reviewUpdateMethod, resolveReview)
	before := readReview(runtime, installed)
	assertReviewToolRefusal(t, runtime, `{"id":"example-review","expected_revision":1,"status":"resolved"}`, "invocationConflict")
	invoke := pluginCLIInvocation(t, runtime)
	arguments := []string{"plugins", "call", "--request", generatedJSON(t, request).String(), "--command-id", "cli_11111111111111111111111111111111"}
	output, stderr, err := invoke(arguments...)
	if err != nil {
		t.Fatalf("CLI lost the private identity refusal: stdout=%s stderr=%s error=%v", output, stderr, err)
	}
	assertReviewCLIReply(t, output, reviewOutcome{Type: "invocationConflict"})
	if after := readReview(runtime, installed); after != before {
		t.Fatalf("conflicting Tool or CLI mutated the review: %+v, want %+v", after, before)
	}
	output, stderr, err = invoke(arguments...)
	if err == nil || len(output) != 0 || !strings.Contains(string(stderr), protocol.ErrDispatchUnconfirmed.Error()) || strings.Contains(string(stderr), runtimeclient.ErrAcknowledgementUnknown.Error()) || strings.Contains(string(stderr), protocol.ErrKeyConflict.Error()) {
		t.Fatalf("conflicting private receipt became a definite recovery: stdout=%s stderr=%s error=%v", output, stderr, err)
	}
	recovered := runtime.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{
		IdempotencyKey: arguments[len(arguments)-1]})
	if recovered.Value != nil || recovered.Receipt == nil || recovered.Receipt.Key != arguments[len(arguments)-1] || !errors.Is(recovered.Failure, protocol.ErrDispatchUnconfirmed) || recovered.Failure.Problem().Code != protocol.ErrDispatchUnconfirmed.Error() {
		t.Fatalf("Go accepted another input's private receipt: %+v", recovered)
	}
	if _, err := recovered.Response[*protocol.PluginOutput]("plugins.call"); err == nil {
		t.Fatal("missing unconfirmed plugin error")
	} else if evidence, ok := errors.AsType[*protocol.CommandError](err); !ok || evidence.Evidence.Receipt == nil || evidence.Evidence.Receipt.Key != arguments[len(arguments)-1] || evidence.Evidence.Outcome != protocol.DecisionUnconfirmed {
		t.Fatalf("in-process result lost its command evidence: %v", err)
	}
	if after := readReview(runtime, installed); after != before {
		t.Fatalf("conflicting receipt recovery mutated the review: %+v, want %+v", after, before)
	}
	resolved := before
	resolved.Revision, resolved.Status = 2, "resolved"
	arguments[len(arguments)-1] = "cli_22222222222222222222222222222222"
	output, stderr, err = invoke(arguments...)
	if err != nil {
		t.Fatalf("private conflict prevented a fresh command: stdout=%s stderr=%s error=%v", output, stderr, err)
	}
	assertReviewCLIReply(t, output, reviewOutcome{Type: "updated", Review: &resolved})
	if current := readReview(runtime, installed); current != resolved {
		t.Fatalf("fresh command did not advance the original owner once: %+v, want %+v", current, resolved)
	}
}
