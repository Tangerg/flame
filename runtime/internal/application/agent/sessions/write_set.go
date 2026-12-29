package sessions

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func sortRunsParentFirst(history []HistoryRun) {
	byID := make(map[identity.RunID]run.Run, len(history))
	for _, r := range history {
		byID[r.ID()] = r.Run
	}
	depths := make(map[identity.RunID]int, len(history))
	var depth func(run.Run) int
	depth = func(r run.Run) int {
		if known, ok := depths[r.ID()]; ok {
			return known
		}
		if r.Lineage().IsRoot() {
			depths[r.ID()] = 0
			return 0
		}
		value := depth(byID[r.Lineage().ParentRunID()]) + 1
		depths[r.ID()] = value
		return value
	}
	slices.SortStableFunc(history, func(left, right HistoryRun) int {
		return cmp.Compare(depth(left.Run), depth(right.Run))
	})
}

type TerminalPlan struct {
	runs             []run.Replacement
	items            []transcript.Replacement
	messages         []chat.Message
	checkpointRootID runs.MemberID
}

func newTerminalPlan(
	replacements []run.Replacement,
	items []transcript.Replacement,
	messages []chat.Message,
	checkpointRootID string,
) (TerminalPlan, error) {
	checkpointRoot, err := runs.ParseMember(checkpointRootID)
	if err != nil {
		return TerminalPlan{}, fmt.Errorf("sessions: terminal plan checkpoint root: %w", err)
	}
	terminal := TerminalPlan{
		runs:             slices.Clone(replacements),
		items:            slices.Clone(items),
		messages:         cloneSnapshotMessages(messages),
		checkpointRootID: checkpointRoot,
	}
	if err := terminal.validate(); err != nil {
		return TerminalPlan{}, err
	}
	return terminal, nil
}

func (t TerminalPlan) RootRun() (run.Run, bool) {
	if len(t.runs) == 0 {
		return run.Run{}, false
	}
	root := t.runs[len(t.runs)-1].State()
	return root, root.Lineage().IsRoot()
}

func (t TerminalPlan) Runs() []run.Replacement { return slices.Clone(t.runs) }

func (t TerminalPlan) Items() []transcript.Replacement { return slices.Clone(t.items) }

func (t TerminalPlan) Messages() []chat.Message { return cloneSnapshotMessages(t.messages) }

func (t TerminalPlan) CheckpointRootID() string { return t.checkpointRootID.String() }

func (t TerminalPlan) validate() error {
	root, ok := t.RootRun()
	if !ok {
		return errors.New("sessions: terminal plan must end with one root run")
	}
	ownedRuns, err := t.validateRuns(root)
	if err != nil {
		return err
	}
	seenItems := make(map[identity.ItemID]struct{}, len(t.items))
	for index, replacement := range t.items {
		item := replacement.State()
		_, owned := ownedRuns[item.RunID()]
		if item.ID().IsZero() || item.SessionID() != root.SessionID() || !owned || (item.Status() != transcript.ItemIncomplete && !replacement.WithdrawsQuestion()) {
			return fmt.Errorf("sessions: terminal plan item[%d] is not an abandoned item or withdrawn question owned by its run tree", index)
		}
		if _, duplicate := seenItems[item.ID()]; duplicate {
			return fmt.Errorf("sessions: terminal plan repeats item %q", item.ID())
		}
		seenItems[item.ID()] = struct{}{}
	}
	for index, message := range t.messages {
		if err := message.Validate(); err != nil {
			return fmt.Errorf("sessions: terminal plan message[%d]: %w", index, err)
		}
	}
	return nil
}

func (t TerminalPlan) validateRuns(root run.Run) (map[identity.RunID]struct{}, error) {
	rootOutcome, rootTerminal := root.Outcome()
	members := make([]run.TreeMember, 0, len(t.runs))
	ownedRuns := make(map[identity.RunID]struct{}, len(t.runs))
	actualOrder := make([]identity.RunID, 0, len(t.runs))
	for index, replacement := range t.runs {
		if err := validateTerminalRunReplacement(replacement); err != nil {
			return nil, fmt.Errorf("sessions: terminal plan run[%d]: %w", index, err)
		}
		settled := replacement.State()
		if settled.SessionID() != root.SessionID() {
			return nil, fmt.Errorf("sessions: terminal plan run %q belongs to session %q, want %q", settled.ID(), settled.SessionID(), root.SessionID())
		}
		if outcome, terminal := settled.Outcome(); !terminal || !rootTerminal || outcome != rootOutcome {
			return nil, fmt.Errorf("sessions: terminal plan run %q has a different terminal outcome", settled.ID())
		}
		if _, duplicate := ownedRuns[settled.ID()]; duplicate {
			return nil, fmt.Errorf("sessions: terminal plan repeats run %q", settled.ID())
		}
		ownedRuns[settled.ID()] = struct{}{}
		actualOrder = append(actualOrder, settled.ID())
		members = append(members, run.TreeMember{RunID: settled.ID(), Lineage: settled.Lineage()})
	}
	tree, err := run.NewTree(root.ID(), members)
	if err != nil {
		return nil, fmt.Errorf("sessions: terminal plan run tree: %w", err)
	}
	if !slices.Equal(actualOrder, tree.Postorder()) {
		return nil, errors.New("sessions: terminal plan runs are not in canonical postorder")
	}
	return ownedRuns, nil
}

func validateTerminalRunReplacement(replacement run.Replacement) error {
	if err := replacement.Validate(); err != nil {
		return err
	}
	state := replacement.State()
	outcome, _ := state.Outcome()
	switch outcome {
	case runoutcome.Canceled, runoutcome.Lost:
		return nil
	default:
		return fmt.Errorf("terminal run replacement has unsupported outcome %q", outcome)
	}
}
