package runs

import (
	"errors"
	"fmt"
	"slices"
	"time"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type WaitingSubtreeCancellationCommit struct {
	state waitingSubtreeCancellationState
}

type waitingSubtreeCancellationState struct {
	CommitID      CommitID
	partition     waitingCancellationTree
	Checkpoint    ExecutorCheckpoint
	TerminalRuns  []rundomain.Replacement
	TerminalItems []transcript.Replacement
	Resume        *rundomain.TreeResumeDraft
	OpeningEvents []EventCommit
}

func newWaitingSubtreeCancellationCommit(
	state waitingSubtreeCancellationState,
) (WaitingSubtreeCancellationCommit, error) {
	state.Checkpoint = state.Checkpoint.Clone()
	state.TerminalRuns = slices.Clone(state.TerminalRuns)
	state.TerminalItems = slices.Clone(state.TerminalItems)
	if state.Resume != nil {
		resume := cloneOpeningResume(*state.Resume)
		state.Resume = &resume
	}
	state.OpeningEvents = cloneEventCommits(state.OpeningEvents)
	commit := WaitingSubtreeCancellationCommit{state: state}
	if err := commit.Validate(); err != nil {
		return WaitingSubtreeCancellationCommit{}, err
	}
	return commit, nil
}

func (w WaitingSubtreeCancellationCommit) CommitID() CommitID {
	return w.state.CommitID
}

func (w WaitingSubtreeCancellationCommit) RootRunID() identity.RunID {
	return w.state.partition.root.ID()
}

func (w WaitingSubtreeCancellationCommit) TargetRunID() identity.RunID {
	return w.state.partition.target.ID()
}

func (w WaitingSubtreeCancellationCommit) SessionID() identity.SessionID {
	return w.state.partition.root.SessionID()
}

func (w WaitingSubtreeCancellationCommit) ParkedRuns() []rundomain.Run {
	return slices.Clone(w.state.partition.parkedRuns)
}

func (w WaitingSubtreeCancellationCommit) ResultRoot() rundomain.Run {
	if resume := w.state.Resume; resume != nil {
		return resume.Runs[len(resume.Runs)-1].State()
	}
	return w.state.partition.root
}

func (w WaitingSubtreeCancellationCommit) ExpectedPending() Pending {
	return w.state.partition.pending.Clone()
}

func (w WaitingSubtreeCancellationCommit) RemainingPending() (Pending, bool) {
	tree := w.state.partition
	if !tree.staysWaiting() {
		return Pending{}, false
	}
	pending := tree.pending
	pending.Continuations = tree.survivingContinuations
	pending.Interrupts = tree.survivingInterrupts
	return pending.Clone(), true
}

func (w WaitingSubtreeCancellationCommit) Checkpoint() ExecutorCheckpoint {
	return w.state.Checkpoint.Clone()
}

func (w WaitingSubtreeCancellationCommit) TerminalRuns() []rundomain.Replacement {
	return slices.Clone(w.state.TerminalRuns)
}

func (w WaitingSubtreeCancellationCommit) TerminalItems() []transcript.Replacement {
	return slices.Clone(w.state.TerminalItems)
}

func (w WaitingSubtreeCancellationCommit) ResumedRuns() []rundomain.Replacement {
	if w.state.Resume == nil {
		return nil
	}
	return slices.Clone(w.state.Resume.Runs)
}

func (w WaitingSubtreeCancellationCommit) OpeningEvents() []EventCommit {
	return cloneEventCommits(w.state.OpeningEvents)
}

type WaitingSubtreeCancellationResult struct {
	TargetRun rundomain.Run
	RootRun   rundomain.Run
}

type waitingCancellationValidation struct {
	commit            waitingSubtreeCancellationState
	finishedAtByRunID map[identity.RunID]time.Time
}

func (w WaitingSubtreeCancellationCommit) Validate() error {
	c := w.state
	if err := c.CommitID.Validate(); err != nil {
		return fmt.Errorf("runs: waiting cancellation: %w", err)
	}
	if err := c.Checkpoint.ValidateOwnership(c.partition.pending.Root().MemberID, c.partition.root.SessionID()); err != nil {
		return fmt.Errorf("runs: waiting cancellation checkpoint ownership: %w", err)
	}
	validation := waitingCancellationValidation{commit: c, finishedAtByRunID: make(map[identity.RunID]time.Time, len(c.TerminalRuns))}
	if err := validation.validateTerminalRuns(); err != nil {
		return err
	}
	if err := validation.validateTerminalItems(); err != nil {
		return err
	}
	if c.partition.staysWaiting() {
		if c.Resume != nil || len(c.OpeningEvents) != 0 {
			return errors.New("runs: cancellation with surviving input requests cannot open Segments")
		}
		return nil
	}
	if c.Resume == nil {
		return errors.New("runs: cancellation of the last input request requires a resumed tree")
	}
	if err := c.Resume.ValidateForTree(c.partition.root.SessionID(), c.partition.root.ID()); err != nil {
		return fmt.Errorf("runs: waiting cancellation Resume: %w", err)
	}
	if len(c.Resume.Runs) != len(c.partition.survivingContinuations) {
		return errors.New("runs: resumed cancellation must cover all surviving Runs")
	}
	for index, member := range c.partition.survivingContinuations {
		if c.Resume.Runs[index].State().ID() != member.RunID {
			return fmt.Errorf("runs: cancellation resume[%d] must open surviving Run %q", index, member.RunID)
		}
	}
	return validation.validateOpeningEvents()
}

func (w *waitingCancellationValidation) validateTerminalRuns() error {
	c := w.commit
	if len(c.TerminalRuns) != len(c.partition.targetSubtree) {
		return fmt.Errorf(
			"runs: waiting cancellation has %d terminal Runs, target subtree requires %d",
			len(c.TerminalRuns),
			len(c.partition.targetSubtree),
		)
	}
	for index, replacement := range c.TerminalRuns {
		if err := replacement.Validate(); err != nil {
			return fmt.Errorf("runs: waiting cancellation Run[%d]: %w", index, err)
		}
		expected := replacement.Expected()
		run := replacement.State()
		parked := c.partition.targetSubtree[index]
		expectedRunID := parked.ID()
		switch {
		case run.ID() != expectedRunID:
			return fmt.Errorf("runs: waiting cancellation Run[%d] is %q, want %q", index, run.ID(), expectedRunID)
		case run.SessionID() != c.partition.root.SessionID():
			return fmt.Errorf("runs: waiting cancellation Run[%d] Session mismatch", index)
		case !expected.Equal(parked):
			return fmt.Errorf("runs: waiting cancellation Run[%d] does not replace its parked Run", index)
		case !run.Canceled():
			return fmt.Errorf("runs: waiting cancellation Run[%d] is not canceled", index)
		}
		w.finishedAtByRunID[run.ID()] = run.FinishedAt()
	}
	return nil
}

type canceledItemOwner struct {
	runID identity.RunID
	kind  transcript.ItemKind
}

func (w *waitingCancellationValidation) canceledItemOwners() (map[identity.ItemID]canceledItemOwner, error) {
	tree := w.commit.partition
	pending := tree.pending
	owners := make(map[identity.ItemID]canceledItemOwner)
	for _, request := range pending.Interrupts {
		if id, canceled := tree.canceledMembers[request.MemberID]; canceled {
			kind := transcript.ToolCall
			if request.Type() == rundomain.InterruptQuestion {
				kind = transcript.QuestionItem
			}
			owners[request.ItemID] = canceledItemOwner{id, kind}
		}
	}
	for _, continuation := range pending.Continuations {
		if _, canceled := tree.canceledMembers[continuation.MemberID]; !canceled {
			continue
		}
		for _, drained := range continuation.DrainedTools {
			if _, duplicate := owners[drained.ItemID]; duplicate {
				return nil, fmt.Errorf("runs: waiting cancellation Tool Item %q has multiple terminal roles", drained.ItemID)
			}
			owners[drained.ItemID] = canceledItemOwner{continuation.RunID, transcript.ToolCall}
		}
	}
	return owners, nil
}

func (w *waitingCancellationValidation) validateTerminalItems() error {
	c := w.commit
	expectedByItemID, err := w.canceledItemOwners()
	if err != nil {
		return err
	}
	if len(c.TerminalItems) != len(expectedByItemID) {
		return fmt.Errorf("runs: waiting cancellation has %d terminal Items, want %d", len(c.TerminalItems), len(expectedByItemID))
	}
	seen := make(map[identity.ItemID]struct{}, len(c.TerminalItems))
	for index, replacement := range c.TerminalItems {
		expectedItem := replacement.Expected()
		owner, expected := expectedByItemID[expectedItem.ID()]
		if !expected || expectedItem.SessionID() != c.partition.root.SessionID() ||
			expectedItem.RunID() != owner.runID || expectedItem.Kind() != owner.kind {
			return fmt.Errorf("runs: waiting cancellation terminal Item[%d] is outside the canceled subtree", index)
		}
		if _, duplicate := seen[expectedItem.ID()]; duplicate {
			return fmt.Errorf("runs: waiting cancellation repeats terminal Item %q", expectedItem.ID())
		}
		seen[expectedItem.ID()] = struct{}{}
		finishedAt := w.finishedAtByRunID[owner.runID]
		if owner.kind == transcript.QuestionItem {
			decision := replacement.State().Decision()
			if !replacement.WithdrawsQuestion() || decision.By != transcript.ResolutionOwnerCancel || !decision.At.Equal(finishedAt) {
				return fmt.Errorf("runs: question %q was not withdrawn with its Run", expectedItem.ID())
			}
			continue
		}
		if err := validateAbandonedToolReplacement(replacement, finishedAt); err != nil {
			return fmt.Errorf("runs: waiting cancellation terminal Item %q: %w", expectedItem.ID(), err)
		}
	}
	return nil
}

func validateAbandonedToolReplacement(replacement transcript.Replacement, finishedAt time.Time) error {
	state := replacement.State()
	call, present := state.ToolCall()
	if !present || replacement.Expected().Status() != transcript.ItemRunning {
		return errors.New("tool Item is not a running ToolCall")
	}
	if state.Status() != transcript.ItemIncomplete {
		return errors.New("tool replacement is not abandoned")
	}
	if call.Failure == nil || call.Failure.Kind != tool.FailureExecution {
		return errors.New("tool replacement has an invalid failure")
	}
	if !call.FinishedAt.Equal(finishedAt) {
		return errors.New("tool replacement finishes at another time than its Run")
	}
	return nil
}

func (w *waitingCancellationValidation) validateOpeningEvents() error {
	c := w.commit
	for index, event := range c.OpeningEvents {
		if !event.CommitID.IsZero() {
			return fmt.Errorf("runs: waiting cancellation opening event[%d] carries a top-level event commit identity", index)
		}
		if err := event.Validate(); err != nil {
			return fmt.Errorf("runs: waiting cancellation opening event[%d]: %w", index, err)
		}
		if err := validateOpeningProjection(event); err != nil {
			return fmt.Errorf("runs: waiting cancellation opening event[%d]: %w", index, err)
		}
		if event.SessionID != c.partition.root.SessionID() || len(event.Items) == 0 || len(event.ConversationMessages) != 0 {
			return fmt.Errorf("runs: waiting cancellation opening event[%d] is not item-only", index)
		}
		if _, exists := c.partition.survivingRuns[event.RunID]; !exists {
			return fmt.Errorf("runs: waiting cancellation opening event[%d] names removed Run %q", index, event.RunID)
		}
	}
	return nil
}
