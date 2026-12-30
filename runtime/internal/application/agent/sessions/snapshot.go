package sessions

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (s Snapshot) Validate() error {
	if err := s.Plan.Validate(); err != nil {
		return fmt.Errorf("snapshot plan: %w", err)
	}
	return s.validateHistory()
}

func (s HistorySnapshot) validateHistory() error {
	// The Session anchors every ownership comparison below, so an unbuilt one
	// would make an all-zero snapshot self-consistent.
	if s.Session.ID().IsZero() {
		return errors.New("snapshot carries no session")
	}
	if err := conversation.ValidateMessages(s.Messages); err != nil {
		return fmt.Errorf("snapshot conversation: %w", err)
	}
	runs, err := s.validateRuns()
	if err != nil {
		return err
	}
	if !s.InheritedThrough.IsZero() {
		root := runs[s.InheritedThrough]
		if root == nil || !root.Lineage().IsRoot() {
			return fmt.Errorf("snapshot inherited boundary %q is not a root run", s.InheritedThrough)
		}
	}
	items, err := s.validateItems(runs)
	if err != nil {
		return err
	}
	for _, r := range s.Runs {
		lineage := r.Lineage()
		if lineage.IsRoot() {
			continue
		}
		item, found := items[lineage.SpawnedByItemID()]
		if !found {
			return fmt.Errorf("snapshot run %q references unknown spawning item %q", r.ID(), lineage.SpawnedByItemID())
		}
		if err := item.ValidateSpawns(r.SessionID(), lineage.ParentRunID()); err != nil {
			return fmt.Errorf("snapshot child run %q: %w", r.ID(), err)
		}
	}
	return s.ValidateToolResults()
}

func (s HistorySnapshot) validateRuns() (map[identity.RunID]*HistoryRun, error) {
	runs := make(map[identity.RunID]*HistoryRun, len(s.Runs))
	var root *HistoryRun
	for i := range s.Runs {
		r := &s.Runs[i]
		if r.ID().IsZero() || r.SessionID() != s.Session.ID() {
			return nil, fmt.Errorf("snapshot run %q belongs to session %q, want %q", r.ID(), r.SessionID(), s.Session.ID())
		}
		if _, exists := runs[r.ID()]; exists {
			return nil, fmt.Errorf("snapshot contains duplicate run %q", r.ID())
		}
		if err := r.validateFinished(); err != nil {
			return nil, err
		}
		if count, known := r.MessageMark().Count(); known && count > len(s.Messages) {
			return nil, fmt.Errorf("snapshot run %q has invalid message watermark %s", r.ID(), r.MessageMark())
		}
		// Admission order puts a parent before all of its children, so a
		// child can only name a parent already seen in the current tree.
		if r.Lineage().IsRoot() {
			root = r
		} else {
			parent := runs[r.Lineage().ParentRunID()]
			if root == nil || root.ID() != r.RootID() || parent == nil || parent.RootID() != root.ID() {
				return nil, fmt.Errorf("snapshot child run %q does not follow its parent in the same tree", r.ID())
			}
			if !root.Capabilities().ChildRuns {
				return nil, fmt.Errorf("snapshot child run %q belongs to root %q whose run capabilities disallow child runs", r.ID(), root.ID())
			}
		}
		runs[r.ID()] = r
	}
	return runs, nil
}

func (s HistorySnapshot) validateItems(runs map[identity.RunID]*HistoryRun) (map[identity.ItemID]transcript.Item, error) {
	items := make(map[identity.ItemID]transcript.Item, len(s.Items))
	started := make(map[identity.RunID]struct{}, len(runs))
	for _, item := range s.Items {
		if item.ID().IsZero() || item.SessionID() != s.Session.ID() {
			return nil, fmt.Errorf("snapshot item %q belongs to session %q, want %q", item.ID(), item.SessionID(), s.Session.ID())
		}
		if _, exists := items[item.ID()]; exists {
			return nil, fmt.Errorf("snapshot contains duplicate item %q", item.ID())
		}
		items[item.ID()] = item
		owner, found := runs[item.RunID()]
		if !found {
			return nil, fmt.Errorf("snapshot item %q references unknown run %q", item.ID(), item.RunID())
		}
		if item.Kind() == transcript.Compaction {
			if limit, root := owner.MessageMark().Count(); root && item.Body().(transcript.CompactionBody).CoveredMessages > limit {
				return nil, fmt.Errorf("summary %q reaches past its run", item.ID())
			}
		}
		if _, seen := started[item.RunID()]; seen && item.OpensRun() {
			return nil, fmt.Errorf("opening item %q follows other items in run %q", item.ID(), item.RunID())
		}
		started[item.RunID()] = struct{}{}
		switch item.Status() {
		case transcript.ItemCompleted, transcript.ItemIncomplete:
		case transcript.ItemRunning:
			return nil, fmt.Errorf("snapshot terminal run item %q is still running", item.ID())
		default:
			return nil, fmt.Errorf("snapshot item %q has unknown status %q", item.ID(), item.Status())
		}
		if call, _ := item.ToolCall(); call.Failure != nil && item.Status() != transcript.ItemIncomplete {
			return nil, fmt.Errorf("snapshot item %q has an invalid tool failure", item.ID())
		}
	}
	return items, nil
}
