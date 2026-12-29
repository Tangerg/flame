package sessions

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (c *Coordinator) copyForkMaterial(
	source ForkMaterial,
	child session.Session,
	boundary ForkBoundary,
) (ForkMaterial, error) {
	projection := newForkSnapshotProjection(c, source, child, boundary)
	if err := projection.selectRuns(); err != nil {
		return ForkMaterial{}, err
	}
	projection.selectItems()
	projection.copyInputs()
	if err := projection.copyRuns(); err != nil {
		return ForkMaterial{}, err
	}
	if err := projection.copyItems(); err != nil {
		return ForkMaterial{}, err
	}
	projection.copyToolResults()
	for _, capture := range source.PlanBoundaries {
		if id, copied := projection.runIDs[capture.RunID]; copied {
			capture.RunID = id
			projection.forked.PlanBoundaries = append(projection.forked.PlanBoundaries, capture)
		}
	}
	return projection.forked, nil
}

type forkSnapshotProjection struct {
	coordinator *Coordinator
	source      ForkMaterial
	childID     identity.SessionID
	boundary    ForkBoundary
	runByID     map[identity.RunID]HistoryRun
	runIDs      map[identity.RunID]identity.RunID
	itemIDs     map[identity.ItemID]identity.ItemID
	forked      ForkMaterial
}

func newForkSnapshotProjection(
	coordinator *Coordinator,
	source ForkMaterial,
	child session.Session,
	boundary ForkBoundary,
) *forkSnapshotProjection {
	childID := child.ID()
	runByID := make(map[identity.RunID]HistoryRun, len(source.Runs))
	for _, value := range source.Runs {
		runByID[value.ID()] = value
	}
	return &forkSnapshotProjection{
		coordinator: coordinator,
		source:      source,
		childID:     childID,
		boundary:    boundary,
		runByID:     runByID,
		runIDs:      make(map[identity.RunID]identity.RunID, len(boundary.RunIDs)),
		itemIDs:     make(map[identity.ItemID]identity.ItemID),
		forked: ForkMaterial{Origin: ForkOrigin{SessionID: source.Session.ID(), HistoryID: source.Info.HistoryID, ThroughRunID: boundary.RunID},
			HistorySnapshot: HistorySnapshot{Session: child, Messages: boundary.Messages},
		},
	}
}

func (p *forkSnapshotProjection) selectRuns() error {
	for _, sourceID := range p.boundary.RunIDs {
		value, found := p.runByID[sourceID]
		if !found {
			return fmt.Errorf("sessions: fork boundary references missing run %q", sourceID)
		}
		if !value.State().IsTerminal() {
			return fmt.Errorf("sessions: fork boundary run %q is not terminal", sourceID)
		}
		p.runIDs[sourceID] = p.coordinator.newRunID()
		origin := &p.forked.Origin
		origin.Runs = append(origin.Runs, RunCopy{Original: sourceID, Copy: p.runIDs[sourceID]})
	}
	p.forked.Runs = make([]HistoryRun, 0, len(p.boundary.RunIDs))
	return nil
}

func (p *forkSnapshotProjection) selectItems() {
	for _, item := range p.source.Items {
		if _, selected := p.runIDs[item.RunID()]; selected {
			p.mapItem(item.ID(), item.Decision().By != "")
		}
	}
	p.forked.Items = make([]transcript.Item, 0, len(p.itemIDs))
}

func (p *forkSnapshotProjection) copyRuns() error {
	for _, sourceID := range p.boundary.RunIDs {
		value := p.runByID[sourceID]
		lineage, err := p.remapLineage(sourceID, value.Lineage())
		if err != nil {
			return err
		}
		copied, err := value.Fork(p.childID, p.runIDs[sourceID], lineage)
		if err != nil {
			return fmt.Errorf("sessions: copy fork run %q: %w", sourceID, err)
		}
		p.forked.Runs = append(p.forked.Runs, HistoryRun{Run: copied, Usage: value.Usage})
	}
	return nil
}

func (p *forkSnapshotProjection) remapLineage(
	sourceID identity.RunID,
	lineage run.Lineage,
) (run.Lineage, error) {
	if !lineage.IsChild() {
		return lineage, nil
	}
	spawnedBy, itemFound := p.itemIDs[lineage.SpawnedByItemID()]
	parentID, parentFound := p.runIDs[lineage.ParentRunID()]
	rootID, rootFound := p.runIDs[lineage.RootRunID()]
	if !itemFound || !parentFound || !rootFound {
		return run.Lineage{}, fmt.Errorf("sessions: fork run %q has lineage outside the selected boundary", sourceID)
	}
	return run.NewLineage(spawnedBy, parentID, rootID)
}

func (p *forkSnapshotProjection) copyItems() error {
	for _, value := range p.source.Items {
		newID, selected := p.itemIDs[value.ID()]
		if !selected {
			continue
		}
		copied, err := value.Fork(
			p.childID,
			p.runIDs[value.RunID()],
			newID,
		)
		if err != nil {
			return fmt.Errorf("sessions: copy fork item %q: %w", value.ID(), err)
		}
		p.forked.Items = append(p.forked.Items, copied)
	}
	return nil
}

func (p *forkSnapshotProjection) copyToolResults() {
	blobs := make(map[transcript.ToolResultID]transcript.ToolResultBlob, len(p.source.ToolResults))
	for _, blob := range p.source.ToolResults {
		blobs[blob.ID] = blob
	}
	for _, item := range p.forked.Items {
		ref, present := item.ToolResultRef()
		if !present {
			continue
		}
		blob, found := blobs[ref.ID]
		if !found {
			continue
		}
		blob.SessionID = p.childID
		p.forked.ToolResults = append(p.forked.ToolResults, blob)
	}
}

func (p *forkSnapshotProjection) mapItem(id identity.ItemID, request bool) identity.ItemID {
	if mapped, ok := p.itemIDs[id]; ok {
		return mapped
	}
	mapped := runs.NewItemID()
	p.itemIDs[id] = mapped
	p.forked.Origin.Items = append(p.forked.Origin.Items, ItemCopy{Original: id, Copy: mapped, Request: request})
	return mapped
}

func (p *forkSnapshotProjection) copyInputs() {
	for _, input := range p.source.Inputs {
		root, ok := p.runIDs[input.RootRunID]
		if !ok {
			continue
		}
		input.ItemID = p.mapItem(input.ItemID, false)
		input.RootRunID = root
		p.forked.Inputs = append(p.forked.Inputs, input)
	}
}
