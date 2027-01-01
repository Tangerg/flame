package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) MeasureContext(ctx context.Context, sessionID string) (protocol.SessionContext, error) {
	measured, err := c.client.GetSessionContext(ctx, protocol.GetSessionRequest{SessionID: sessionID})
	if err != nil {
		return protocol.SessionContext{}, classifyError(err)
	}
	if measured == nil || measured.SessionID != sessionID {
		return protocol.SessionContext{}, runtimeContractViolation("session %q has the context of another one", sessionID)
	}
	return *measured, nil
}

func (c *Connection) CompactSession(ctx context.Context, in protocol.CompactSessionRequest) error {
	const method = "sessions.compact"
	// A compaction does not start over because nobody saw it start.
	action := in
	action.Condition = ""
	_, err := c.carryOut(ctx, journal.Write{Method: method, Action: action}, c.command(method, in, c.client.CompactSession))
	return err
}
