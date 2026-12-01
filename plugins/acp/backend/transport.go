package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/acp/jsonrpc"
)

type sessionTransport struct {
	acp.Transport
	promptSent func(acp.SessionID)
}

func (t *sessionTransport) Connect(ctx context.Context) (acp.Connection, error) {
	connection, err := t.Transport.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &sessionConnection{Connection: connection, promptSent: t.promptSent}, nil
}

type sessionConnection struct {
	acp.Connection
	promptSent func(acp.SessionID)
}

// Cancellation can be sent only after the original prompt has reached the transport.
func (c *sessionConnection) Write(ctx context.Context, message jsonrpc.Message) error {
	req, ok := message.(*jsonrpc.Request)
	if !ok || req.Method != "session/prompt" {
		return c.Connection.Write(ctx, message)
	}
	var prompt acp.PromptRequest
	if err := json.Unmarshal(req.Params, &prompt); err != nil {
		return fmt.Errorf("decode outgoing ACP prompt: %w", err)
	}
	if err := c.Connection.Write(ctx, message); err != nil {
		return err
	}
	c.promptSent(prompt.SessionID)
	return nil
}
