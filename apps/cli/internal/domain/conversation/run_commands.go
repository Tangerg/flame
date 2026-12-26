package conversation

import (
	"iter"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Session updates replace a committed projection or affect only live presentation.
type SessionUpdate struct {
	Snapshot   *SessionSnapshot
	Preview    *protocol.PreviewDelta
	PreviewEnd *protocol.PreviewEnd
}

type Observation struct {
	Snapshot SessionSnapshot
	Updates  iter.Seq2[SessionUpdate, error]
}

type CancelRun struct {
	protocol.SessionKey
	RunID  string
	Reason string
}
