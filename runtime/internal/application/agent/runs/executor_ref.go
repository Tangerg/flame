package runs

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/identity"
)

var ErrInvalidExecutorRef = errors.New("runs: invalid executor reference")

type ExecutorRef struct {
	SessionID  identity.SessionID
	ExecutorID string
}
