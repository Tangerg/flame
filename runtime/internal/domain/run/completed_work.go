package run

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"
)

// CompletedWork is what a completed root Run and its child Runs did.
type CompletedWork struct {
	RunID      identity.RunID
	SessionID  identity.SessionID
	FinishedAt time.Time
	ToolCalls  int64
	Compacted  bool
}
