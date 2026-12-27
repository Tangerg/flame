package conversation

import (
	"iter"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Session updates replace a committed projection or affect only live presentation.
type SessionUpdate struct {
	Snapshot   *View
	Preview    *protocol.PreviewDelta
	PreviewEnd *protocol.PreviewEnd
}

// A watch opens with a snapshot. Later changes apply to the reader's view,
// including any earlier pages it loaded while the stream was open.
type SessionEvent struct {
	Snapshot   *View
	Change     func(View) (View, error)
	Preview    *protocol.PreviewDelta
	PreviewEnd *protocol.PreviewEnd
}

func (e SessionEvent) Resolve(current View) (SessionUpdate, error) {
	if e.Change != nil {
		next, err := e.Change(current)
		if err != nil {
			return SessionUpdate{}, err
		}
		return SessionUpdate{Snapshot: &next}, nil
	}
	return SessionUpdate{Snapshot: e.Snapshot, Preview: e.Preview, PreviewEnd: e.PreviewEnd}, nil
}

type Observation struct {
	Snapshot View
	Updates  iter.Seq2[SessionEvent, error]
}

type CancelRun struct {
	protocol.SessionKey
	RunID  string
	Reason string
}
