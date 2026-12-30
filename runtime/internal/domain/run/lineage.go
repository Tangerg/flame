package run

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
)

var errInvalidLineage = errors.New("invalid lineage")

// A root has no incoming edge. Only a child carries a parent, a spawning
// Item and a reference to the original root.
type Lineage struct {
	spawnedByItemID identity.ItemID
	parentRunID     identity.RunID
	rootRunID       identity.RunID
}

func NewLineage(id, root, parent identity.RunID, spawnedBy identity.ItemID) (Lineage, error) {
	if err := root.Validate(); err != nil {
		return Lineage{}, fmt.Errorf("%w: root %w", errInvalidLineage, err)
	}
	if id == root {
		if !parent.IsZero() || !spawnedBy.IsZero() {
			return Lineage{}, fmt.Errorf("%w: root run %q has a parent or spawning item", errInvalidLineage, id)
		}
		return Lineage{}, nil
	}
	if err := parent.Validate(); err != nil {
		return Lineage{}, fmt.Errorf("%w: parent %w", errInvalidLineage, err)
	}
	if err := spawnedBy.Validate(); err != nil {
		return Lineage{}, fmt.Errorf("%w: spawned-by %w", errInvalidLineage, err)
	}
	lineage := Lineage{spawnedByItemID: spawnedBy, parentRunID: parent, rootRunID: root}
	if err := lineage.Validate(id); err != nil {
		return Lineage{}, err
	}
	return lineage, nil
}

func (l Lineage) SpawnedByItemID() identity.ItemID { return l.spawnedByItemID }

func (l Lineage) ParentRunID() identity.RunID { return l.parentRunID }

func (l Lineage) IsRoot() bool { return l.parentRunID.IsZero() }

func (l Lineage) IsChild() bool { return !l.IsRoot() }

func (l Lineage) Validate(id identity.RunID) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %w", errInvalidLineage, err)
	}
	switch id {
	case l.parentRunID:
		return fmt.Errorf("%w: child run %q is its own parent", errInvalidLineage, id)
	case l.rootRunID:
		return fmt.Errorf("%w: child run %q is its own root", errInvalidLineage, id)
	}
	return nil
}

func (r Run) RootID() identity.RunID {
	if r.lineage.IsRoot() {
		return r.id
	}
	return r.lineage.rootRunID
}

func (r Run) TreeMember() TreeMember {
	return TreeMember{RunID: r.id, Lineage: r.lineage}
}

func (l Lineage) MessageMark(treeMark int) MessageMark {
	if l.IsChild() {
		return UnknownMessageMark()
	}
	return MessageMarkAt(treeMark)
}
