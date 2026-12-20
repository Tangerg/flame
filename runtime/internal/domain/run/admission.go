package run

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

var ErrSessionBusy = errors.New("run: session busy")

type Draft struct {
	RunID             identity.RunID
	SessionID         identity.SessionID
	SpawnedByItemID   identity.ItemID
	ParentRunID       identity.RunID
	RootRunID         identity.RunID
	SegmentID         identity.SegmentID
	ModelSelection    flamemodel.Selection
	GoalIncarnationID goalref.IncarnationID
	GoalRevision      uint64
	// Admission is its only writer, which keeps it immutable for the Run's life by
	// construction.
	Capabilities  Capabilities
	MaxModelCalls int64
	Generation    Generation
	CreatedAt     time.Time
}

func (d Draft) Validate() error {
	if err := d.RunID.Validate(); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if err := d.SessionID.Validate(); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if d.SegmentID.IsZero() {
		return errors.New("run: opening Segment is required")
	}
	if d.CreatedAt.IsZero() {
		return errors.New("run: admission time is required")
	}
	if err := instant.Validate(d.CreatedAt); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	lineage := d.Lineage()
	if err := lineage.Validate(d.RunID); err != nil {
		return err
	}
	if err := d.ModelSelection.ValidateExact(); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if err := d.Generation.Validate(); err != nil {
		return fmt.Errorf("run: generation: %w", err)
	}
	if err := d.Capabilities.Validate(); err != nil {
		return err
	}
	return validateRootOwnership(lineage, d.GoalIncarnationID, d.Capabilities, d.MaxModelCalls)
}

func (d Draft) Lineage() Lineage {
	return Lineage{
		spawnedByItemID: d.SpawnedByItemID,
		parentRunID:     d.ParentRunID,
		rootRunID:       d.RootRunID,
	}
}
