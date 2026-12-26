package conversation

import (
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func OutcomeOf(run protocol.Run) Outcome {
	if run.Outcome == nil {
		return Outcome{}
	}
	return Outcome(*run.Outcome)
}

func ActiveDuration(run protocol.Run) (time.Duration, error) {
	active, err := time.ParseDuration(run.ActiveMS + "ms")
	if err != nil {
		return 0, fmt.Errorf("run %s active duration: %w", run.ID, err)
	}
	return active, nil
}

type ReviewTarget struct {
	protocol.SessionKey
	RequestID string
	RootRunID string
	Condition string
	RunID     string
	ItemID    string
}

func (t ReviewTarget) Target() ReviewTarget { return t }
