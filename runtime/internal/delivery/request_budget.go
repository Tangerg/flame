package delivery

import (
	"context"
	json "encoding/json/v2"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Half of a message is for the open requests. The rest of a session view needs
// far less than the other half.
const maxOpenRequestBytes = protocol.MaximumMessageBytes / 2

// Scope resumes a whole checkpoint. A partial set would leave the remaining
// members unreachable, so all of it has to fit into a session view.
func CheckAnswerBudget(ctx context.Context, key [32]byte, policy *approvals.RuntimePolicy, set sessions.RequestSet) error {
	if len(set.Requests) == 0 || len(set.Requests) > protocol.MaxAnswerBatch {
		return fmt.Errorf("delivery: cannot resume a group of %d requests in one batch", len(set.Requests))
	}
	requests, err := presentRequests(policy, set, actionKey(key).respondAction(ctx, set.Root))
	if err != nil {
		return err
	}
	if err := protocol.ValidateWireTree(requests); err != nil {
		return err
	}
	encoded, err := json.Marshal(requests)
	if err != nil {
		return err
	}
	if len(encoded) > maxOpenRequestBytes {
		return fmt.Errorf("delivery: open requests exceed %d bytes", maxOpenRequestBytes)
	}
	return nil
}
