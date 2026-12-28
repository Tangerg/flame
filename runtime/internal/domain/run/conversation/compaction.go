package conversation

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/scope/core/chat"
)

// Compaction describes a prefix of the original conversation. The transcript
// item that records it determines whether a fork or rollback can see it.
type Compaction struct {
	Summary         string         `json:"summary"`
	CoveredMessages int            `json:"coveredMessages"`
	Replay          []chat.Message `json:"replay,omitempty"`
}

func (c Compaction) Validate() error {
	if c.CoveredMessages < 1 {
		return errors.New("conversation: compaction must cover at least one message")
	}
	if c.Summary == "" || strings.TrimSpace(c.Summary) != c.Summary {
		return errors.New("conversation: compaction requires a nonempty trimmed summary")
	}
	if len(c.Replay) > 0 {
		if err := chat.ValidateTranscript(c.Replay); err != nil {
			return fmt.Errorf("conversation: compaction replay: %w", err)
		}
	}
	return nil
}

func (c Compaction) Clone() Compaction {
	c.Replay = slices.Clone(c.Replay)
	for i := range c.Replay {
		c.Replay[i] = c.Replay[i].Clone()
	}
	return c
}

// View borrows its messages. Callers that change parts must first copy them.
type View struct {
	Prefix *Compaction
	Recent []chat.Message
}

func (v View) Messages() []chat.Message {
	if v.Prefix == nil {
		return v.Recent
	}
	summary := chat.NewSystemMessage("[Earlier conversation summary]\n" + v.Prefix.Summary)
	return slices.Concat([]chat.Message{summary}, v.Prefix.Replay, v.Recent)
}

// The new summary takes in the previous one and its replay as a unit.
// Count only additional original messages beyond that prefix.
func (v View) CoveredThrough(cutoff int) (int, error) {
	if v.Prefix == nil {
		return cutoff, nil
	}
	additional := cutoff - 1 - len(v.Prefix.Replay)
	if additional < 0 {
		return 0, errors.New("conversation: compaction cuts through the previous replay")
	}
	return v.Prefix.CoveredMessages + additional, nil
}
