package runs

import (
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/pagination"
)

const maximumReplayEpochBytes = 128

var errReplaySequenceExhausted = errors.New("runs: replay sequence is exhausted")

type replayEpoch string

func newReplayEpoch() replayEpoch { return replayEpoch(rand.Text()) }

type streamScope struct {
	Epoch     replayEpoch        `json:"e"`
	RunID     identity.RunID     `json:"r"`
	SegmentID identity.SegmentID `json:"g"`
}

func (s streamScope) validate() error {
	if err := identity.ValidateURISafeASCII(string(s.Epoch), maximumReplayEpochBytes); err != nil {
		return fmt.Errorf("replay epoch %w", err)
	}
	if err := s.RunID.Validate(); err != nil {
		return err
	}
	return s.SegmentID.Validate()
}

type replayPosition struct {
	streamScope
	Sequence uint64 `json:"q"`
}

func (s streamScope) cursor(sequence uint64) (string, error) {
	return pagination.EncodeToken(replayPosition{streamScope: s, Sequence: sequence}, identity.MaximumCursorCharacters)
}

func decodeReplayCursor(token string) (replayPosition, error) {
	var position replayPosition
	if err := pagination.DecodeToken(token, identity.MaximumCursorCharacters, &position); err != nil {
		if errors.Is(err, pagination.ErrTokenTooLarge) {
			return replayPosition{}, fmt.Errorf("replay cursor: %w", err)
		}
		return replayPosition{}, errors.New("runs: replay cursor cannot be decoded")
	}
	if err := position.streamScope.validate(); err != nil {
		return replayPosition{}, err
	}
	if position.Sequence == 0 {
		return replayPosition{}, errors.New("replay sequence is zero")
	}
	return position, nil
}
