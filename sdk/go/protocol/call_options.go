package protocol

import "time"

// CommandOptions carries the original key and its expected Runtime scope.
// A plugin query has no command identity.
type CommandOptions struct {
	IdempotencyKey       string
	IdempotencyNamespace string
	// Waiting is a delivery preference, never part of the retained intent.
	WaitMs *int
}

func (o CommandOptions) Command() (*CommandIn, Failure) {
	if o.IdempotencyKey == "" {
		if o.WaitMs != nil || o.IdempotencyNamespace != "" {
			return nil, NewFailure(ErrInvalidParams, "command options require an idempotency key")
		}
		return nil, nil
	}
	if err := ValidateIdempotencyKey(o.IdempotencyKey); err != nil {
		return nil, InvalidParameters(err)
	}
	command := &CommandIn{Key: o.IdempotencyKey, WaitMs: o.WaitMs}
	if err := ValidateWireTree(*command); err != nil {
		return nil, InvalidParameters(err)
	}
	return command, nil
}

func (o CommandOptions) WaitBudget() time.Duration {
	if o.WaitMs != nil {
		return time.Duration(*o.WaitMs) * time.Millisecond
	}
	return MaxCommandWaitMs * time.Millisecond
}
