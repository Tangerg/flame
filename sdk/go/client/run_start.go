package client

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// RunDestination survives removal of the Session and the original command body.
type RunDestination struct {
	SessionID identity.SessionID
	RunID     identity.RunID
}

// StartCaptured checks the original command before preparing a conditional
// opening. The target may be busy, deleted or have a new history on restart.
func (c *Client) StartCaptured(ctx context.Context, options protocol.CommandOptions, prepare func() (protocol.StartRunRequest, error)) (RunDestination, error) {
	var result RunDestination
	key := options.IdempotencyKey
	lookup, err := c.GetCommand(ctx, protocol.GetCommandRequest{Key: key, IncludeResult: new(false)})
	if err != nil {
		return result, err
	}
	if lookup.Key != key {
		return result, protocol.ErrInvalidResponse
	}
	var sessionID, runID string
	switch lookup.State {
	case protocol.LookupAbsent:
		request, err := prepare()
		if err != nil {
			return result, err
		}
		ack, err := c.StartRun(ctx, request, options)
		if err != nil {
			return result, err
		}
		sessionID, runID = ack.SessionID, ack.RunID
	default:
		admission, err := lookup.RunAdmission(options.IdempotencyNamespace, "runs.start", key)
		if err != nil {
			return result, err
		}
		sessionID, runID = admission.SessionID, admission.RunID
	}
	result.SessionID, err = identity.ParseSession(sessionID)
	if err != nil {
		return RunDestination{}, protocol.ErrInvalidResponse
	}
	result.RunID, err = identity.ParseRun(runID)
	if err != nil {
		return RunDestination{}, protocol.ErrInvalidResponse
	}
	return result, nil
}
