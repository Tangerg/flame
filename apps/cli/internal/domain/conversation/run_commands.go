package conversation

import (
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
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

type RespondRun struct {
	CommandID authoring.CommandID
	Decisions InterruptDecisions
}

func (r RespondRun) Validate() error {
	if err := r.CommandID.Validate(); err != nil {
		return err
	}
	return r.Decisions.Validate()
}

func (r RespondRun) Clone() RespondRun {
	r.Decisions = r.Decisions.Clone()
	return r
}

type CancelRun struct {
	protocol.SessionKey
	CommandID authoring.CommandID
	RunID     string
	Reason    string
}
