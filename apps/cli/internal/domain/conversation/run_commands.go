package conversation

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
	"iter"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
)

type EventStream = iter.Seq2[RunEvent, error]

// Event IDs are opaque tokens scoped to SegmentID; callers may return them but
// must never parse or order them.
type SegmentStream struct {
	RunID       string
	SegmentID   string
	UserItemID  string
	HeadEventID string
	Snapshot    *SessionSnapshot
	Events      EventStream
}

type SubscribeRun struct {
	SessionID    string
	RunID        string
	SegmentID    string
	AfterEventID string
	Snapshot     bool
}

type InterruptAnswer struct {
	ItemID string
	Answer Answer
}

type ResumeRun struct {
	CommandID authoring.CommandID
	RunID     string
	Answers   []InterruptAnswer
}

func (r ResumeRun) Equal(other ResumeRun) bool {
	if r.CommandID != other.CommandID || r.RunID != other.RunID {
		return false
	}
	return slices.EqualFunc(r.Answers, other.Answers, func(left, right InterruptAnswer) bool {
		return left.ItemID == right.ItemID && answerEqual(left.Answer, right.Answer)
	})
}

func (r ResumeRun) Clone() ResumeRun {
	answers := r.Answers
	r.Answers = make([]InterruptAnswer, len(answers))
	for index, response := range answers {
		r.Answers[index] = InterruptAnswer{
			ItemID: response.ItemID,
			Answer: CloneAnswer(response.Answer),
		}
	}
	return r
}

type CancelRun struct {
	protocol.SessionKey
	Condition string
	CommandID authoring.CommandID
	RunID     string
	Reason    string
}
