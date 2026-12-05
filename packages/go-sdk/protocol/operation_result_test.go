package protocol_test

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func TestOperationFailurePreservesGoErrorSemantics(t *testing.T) {
	for _, failure := range []error{(protocol.OperationResult{Value: "ok"}).Failure, protocol.ProjectError(nil)} {
		if failure != nil {
			t.Fatalf("successful operation returned a non-nil %T", failure)
		}
	}
	cause := errors.New("local cause")
	refused := protocol.NewFailure(protocol.ErrInvalidParams, "invalid request", cause)
	wrapper := errors.New("caller context")
	projected := protocol.ProjectError(errors.Join(wrapper, refused))
	if !errors.Is(projected, cause) || !errors.Is(projected, wrapper) || !errors.Is(projected, protocol.ErrInvalidParams) || projected.Problem().Detail != "invalid request" {
		t.Fatalf("wrapped operation lost its cause or public problem: %v", projected)
	}
}
