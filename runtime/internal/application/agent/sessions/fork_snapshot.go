package sessions

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// The reader owns the cut. Every reference in this private copy must have
// a destination, including inputs that never became transcript items.
func (m *ForkMaterial) rekey(child session.Session, origin *ForkOrigin) error {
	m.Session = child
	items := make(map[identity.ItemID]identity.ItemID, len(m.Items))
	origin.Items = make([]ItemCopy, 0, len(m.Items))
	mapItem := func(id identity.ItemID, request bool) identity.ItemID {
		if mapped, ok := items[id]; ok {
			return mapped
		}
		mapped := runs.NewItemID()
		items[id] = mapped
		origin.Items = append(origin.Items, ItemCopy{Original: id, Copy: mapped, Request: request})
		return mapped
	}
	for _, item := range m.Items {
		mapItem(item.ID(), item.Decision().By != "")
	}

	// Parents precede their children in admission order.
	runIDs := make(map[identity.RunID]identity.RunID, len(m.Runs))
	origin.Runs = make([]RunCopy, len(m.Runs))
	for i, value := range m.Runs {
		id := runs.NewRunID()
		lineage := value.Lineage()
		if lineage.IsChild() {
			var err error
			lineage, err = run.NewLineage(id, runIDs[value.RootID()], runIDs[lineage.ParentRunID()], items[lineage.SpawnedByItemID()])
			if err != nil {
				return fmt.Errorf("sessions: fork lineage %q: %w", value.ID(), err)
			}
		}
		copied, err := value.Fork(child.ID(), id, lineage)
		if err != nil {
			return fmt.Errorf("sessions: copy fork run %q: %w", value.ID(), err)
		}
		m.Runs[i].Run = copied
		runIDs[value.ID()] = id
		origin.Runs[i] = RunCopy{Original: value.ID(), Copy: id}
	}
	for i, value := range m.Items {
		copied, err := value.Fork(child.ID(), runIDs[value.RunID()], items[value.ID()])
		if err != nil {
			return fmt.Errorf("sessions: copy fork item %q: %w", value.ID(), err)
		}
		m.Items[i] = copied
	}
	for i := range m.ToolResults {
		m.ToolResults[i].SessionID = child.ID()
	}
	for i := range m.Inputs {
		input := &m.Inputs[i]
		input.ItemID = mapItem(input.ItemID, false)
		input.RootRunID = runIDs[input.RootRunID]
	}
	for i := range m.PlanBoundaries {
		capture := &m.PlanBoundaries[i]
		capture.RunID = runIDs[capture.RunID]
	}
	return nil
}
