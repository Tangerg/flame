package conversation

import (
	"errors"
	"fmt"

	"github.com/Tangerg/scope/core/chat"
)

type Compaction struct {
	expectedCount int
	cutoff        int
	prefixAfter   int
	replacement   []chat.Message
}

func NewCompaction(expectedCount, cutoff, prefixAfter int, messages []chat.Message) (Compaction, error) {
	switch {
	case cutoff < 1 || cutoff > expectedCount:
		return Compaction{}, fmt.Errorf("conversation: cannot summarize %d of %d messages", cutoff, expectedCount)
	case prefixAfter < 1 || prefixAfter > len(messages):
		return Compaction{}, errors.New("conversation: compaction requires a replacement prefix")
	}
	if err := ValidateMessages(messages); err != nil {
		return Compaction{}, err
	}
	if len(messages)-prefixAfter != expectedCount-cutoff {
		return Compaction{}, errors.New("conversation: compaction changed the length of the retained history")
	}
	return Compaction{
		expectedCount: expectedCount,
		cutoff:        cutoff,
		prefixAfter:   prefixAfter,
		replacement:   cloneMessages(messages),
	}, nil
}

func (c Compaction) RebaseMessageMark(mark int) (int, error) {
	if mark < 0 || mark > c.expectedCount {
		return 0, fmt.Errorf(
			"conversation: message watermark %d is outside [0,%d]",
			mark, c.expectedCount,
		)
	}
	if mark == 0 {
		return mark, nil
	}
	if mark <= c.cutoff {
		return c.prefixAfter, nil
	}
	return c.prefixAfter + mark - c.cutoff, nil
}

func (c Compaction) ExpectedCount() int       { return c.expectedCount }
func (c Compaction) Messages() []chat.Message { return cloneMessages(c.replacement) }

func cloneMessages(messages []chat.Message) []chat.Message {
	cloned := make([]chat.Message, len(messages))
	for index, message := range messages {
		cloned[index] = message.Clone()
	}
	return cloned
}
