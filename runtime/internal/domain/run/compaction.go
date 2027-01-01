package run

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
)

const MaxCompactionDirectionCharacters = 4096

// CompactionRequest is the purpose of a Run that only replaces the earlier
// conversation of its Session with a summary.
type CompactionRequest struct {
	// Direction is what the user wants the summary to keep or leave out.
	Direction string `json:"direction,omitempty"`
}

func NewCompactionRequest(direction string) (CompactionRequest, error) {
	request := CompactionRequest{Direction: strings.TrimSpace(direction)}
	return request, request.Validate()
}

func (c CompactionRequest) Validate() error {
	if strings.TrimSpace(c.Direction) != c.Direction || !utf8.ValidString(c.Direction) ||
		utf8.RuneCountInString(c.Direction) > MaxCompactionDirectionCharacters {
		return fmt.Errorf("run: a compaction direction must be trimmed UTF-8 of at most %d characters", MaxCompactionDirectionCharacters)
	}
	return nil
}

// A compaction asks nothing of the user, starts no other Run and is no part of
// a Goal's work.
func validateCompaction(request *CompactionRequest, lineage Lineage, goal goalref.IncarnationID, capabilities Capabilities) error {
	if request == nil {
		return nil
	}
	if lineage.IsChild() || !goal.IsZero() || !capabilities.IsEmpty() {
		return errors.New("run: only a root without a goal or capabilities can compact its session")
	}
	return request.Validate()
}

func cloneCompaction(request *CompactionRequest) *CompactionRequest {
	if request == nil {
		return nil
	}
	return new(*request)
}

func equalCompaction(a, b *CompactionRequest) bool {
	return a == b || a != nil && b != nil && *a == *b
}
