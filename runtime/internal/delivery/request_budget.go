package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Scope resumes a whole checkpoint. Publishing a partial set would leave the
// remaining members unreachable. Check the same projection used by openSet.
func CheckAnswerBudget(ctx context.Context, key [32]byte, policy *approvals.RuntimePolicy, set sessions.RequestSet) error {
	if len(set.Requests) == 0 || len(set.Requests) > protocol.MaxAnswerBatch {
		return fmt.Errorf("runs: cannot resume a group of %d requests in one batch", len(set.Requests))
	}
	out, err := presentOpenSet(policy, set, actionKey(key).respondAction(ctx, set.Root))
	if err != nil {
		return err
	}
	if err := protocol.ValidateWireTree(out); err != nil {
		return err
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return err
	}
	// The response must also carry the caller's ID, itself bounded by
	// the request envelope. Choice labels, arguments and plan bodies
	// never have to be echoed in an answer.
	if len(encoded) > protocol.MaximumMessageBytes-MaxRPCBodyBytes {
		return errors.New("runs: open requests exceed the delivery budget")
	}
	return nil
}
