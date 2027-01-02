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
	Lineage           Lineage
	SegmentID         identity.SegmentID
	ModelSelection    flamemodel.Selection
	GoalIncarnationID goalref.IncarnationID
	GoalRevision      uint64
	// Admission is its only writer, which keeps it immutable for the Run's life by
	// construction.
	Capabilities  Capabilities
	MaxModelCalls int64
	Generation    Generation
	Compaction    *CompactionRequest
	CreatedAt     time.Time
}

// Admission binds a newly opened Run to the Goal revision that authorized it.
// Only admission checks the revision. Later Goal edits cannot change the Run.
type Admission struct {
	state        Run
	goalRevision uint64
}

func Admit(draft Draft) (Admission, error) {
	if err := draft.validate(); err != nil {
		return Admission{}, err
	}
	opened := Run{
		sessionID: draft.SessionID, id: draft.RunID, lineage: draft.Lineage,
		modelSelection: draft.ModelSelection, goalIncarnationID: draft.GoalIncarnationID,
		lifecycle: ActiveSegment{ID: draft.SegmentID}, capabilities: draft.Capabilities.Clone(),
		maxModelCalls: draft.MaxModelCalls, generation: draft.Generation.Clone(),
		compaction: cloneCompaction(draft.Compaction),
		createdAt:  draft.CreatedAt.UTC(), updatedAt: draft.CreatedAt.UTC(),
	}
	return Admission{state: opened, goalRevision: draft.GoalRevision}, nil
}

func (a Admission) State() Run { return a.state }

func (a Admission) GoalRevision() uint64 { return a.goalRevision }

func (d Draft) validate() error {
	if err := d.SessionID.Validate(); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if d.SegmentID.IsZero() {
		return errors.New("run: opening segment is required")
	}
	if d.CreatedAt.IsZero() {
		return errors.New("run: admission time is required")
	}
	if err := instant.Validate(d.CreatedAt); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if err := d.Lineage.Validate(d.RunID); err != nil {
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
	if err := validateRootOwnership(d.Lineage, d.GoalIncarnationID, d.Capabilities, d.MaxModelCalls); err != nil {
		return err
	}
	return validateCompaction(d.Compaction, d.Lineage, d.GoalIncarnationID, d.Capabilities)
}
