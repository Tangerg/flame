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
	case expectedCount < 0:
		return Compaction{}, errors.New("conversation: compaction expected count must not be negative")
	case cutoff < 0 || cutoff > expectedCount:
		return Compaction{}, fmt.Errorf("conversation: compaction cutoff %d is outside [0,%d]", cutoff, expectedCount)
	case prefixAfter < 0:
		return Compaction{}, errors.New("conversation: compaction replacement prefix must not be negative")
	case cutoff == 0 && prefixAfter != 0:
		return Compaction{}, errors.New("conversation: content-only compaction cannot introduce a replacement prefix")
	case cutoff > 0 && prefixAfter == 0:
		return Compaction{}, errors.New("conversation: folded compaction requires a replacement prefix")
	}
	if err := ValidateMessages(messages); err != nil {
		return Compaction{}, err
	}
	wantCount := prefixAfter + expectedCount - cutoff
	if len(messages) != wantCount {
		return Compaction{}, fmt.Errorf(
			"conversation: compaction replacement has %d messages, want %d",
			len(messages), wantCount,
		)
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
	if mark == 0 || c.cutoff == 0 {
		return mark, nil
	}
	if mark <= c.cutoff {
		return c.prefixAfter, nil
	}
	return c.prefixAfter + mark - c.cutoff, nil
}

func (c Compaction) ExpectedCount() int       { return c.expectedCount }
func (c Compaction) Cutoff() int              { return c.cutoff }
func (c Compaction) PrefixAfter() int         { return c.prefixAfter }
func (c Compaction) Messages() []chat.Message { return cloneMessages(c.replacement) }

func cloneMessages(messages []chat.Message) []chat.Message {
	cloned := make([]chat.Message, len(messages))
	for index, message := range messages {
		cloned[index] = message.Clone()
	}
	return cloned
}
