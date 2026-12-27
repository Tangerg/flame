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

// A start receipt can name the Run before its first watch update. Only then
// does the binding need to ask for a condition before sending the request.
func (v View) CancelRequest(runID, reason string) protocol.CancelRunRequest {
	run, _ := v.RunByID(runID)
	return protocol.CancelRunRequest{
		SessionKey: v.Info.Key(), RunID: runID, Reason: reason, Condition: run.Actions.Cancel.Condition,
	}
}
