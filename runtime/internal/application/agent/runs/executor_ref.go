package runs

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/identity"
)

var ErrInvalidExecutorRef = errors.New("execution: invalid executor reference")

type ExecutorRef struct {
	SessionID  identity.SessionID
	ExecutorID string
}
