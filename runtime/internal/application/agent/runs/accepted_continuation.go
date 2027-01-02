package runs

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type AcceptedContinuation struct {
	SessionID   identity.SessionID
	Pending     Pending
	Segments    []AcceptedSegment
	InputItemID identity.ItemID
}

type AcceptedSegment struct {
	RunID     identity.RunID     `json:"runId"`
	SegmentID identity.SegmentID `json:"segmentId"`
}

func acceptedSegments(resume run.TreeResume) []AcceptedSegment {
	segments := make([]AcceptedSegment, resume.Len())
	for index, replacement := range resume.Replacements() {
		value := replacement.State()
		segments[index] = AcceptedSegment{RunID: value.ID(), SegmentID: value.ActiveSegmentID()}
	}
	return segments
}

func (a AcceptedContinuation) Validate() error {
	if err := a.SessionID.Validate(); err != nil {
		return fmt.Errorf("accepted continuation session: %w", err)
	}
	if err := a.Pending.Validate(); err != nil {
		return fmt.Errorf("accepted continuation pending: %w", err)
	}
	if len(a.Segments) != len(a.Pending.Continuations) {
		return errors.New("accepted continuation segment set differs from its members")
	}
	seen := make(map[identity.SegmentID]bool, len(a.Segments))
	for index, segment := range a.Segments {
		if segment.RunID != a.Pending.Continuations[index].RunID {
			return errors.New("accepted continuation segment order differs from its members")
		}
		if err := segment.SegmentID.Validate(); err != nil {
			return err
		}
		if seen[segment.SegmentID] {
			return errors.New("accepted continuation repeats a segment")
		}
		seen[segment.SegmentID] = true
	}
	return nil
}

func (a AcceptedContinuation) RootRunID() identity.RunID { return a.Pending.Root().RunID }

func (a AcceptedContinuation) Clone() AcceptedContinuation {
	a.Pending = a.Pending.Clone()
	a.Segments = slices.Clone(a.Segments)
	return a
}
