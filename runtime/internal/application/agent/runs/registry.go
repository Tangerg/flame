package runs

import (
	"fmt"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/run"

	"github.com/Tangerg/flame/sdk/go/identity"
)

type Record struct {
	ID         identity.RunID
	SegmentID  identity.SegmentID
	ExecutorID string
}

type liveSegment struct {
	record Record
	owner  *runTreeOwner
}

type registry struct {
	opening sync.RWMutex
	mu      sync.Mutex
	runs    map[identity.RunID]liveSegment
}

func (r *registry) Open(record Record, owner *runTreeOwner, commit func() error) error {
	r.opening.Lock()
	defer r.opening.Unlock()
	if _, live := r.Get(record.ID); live {
		return fmt.Errorf("runs: Run %q already has an active Segment", record.ID)
	}
	if err := commit(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runs[record.ID] = liveSegment{record: record, owner: owner}
	return nil
}

// An older pump must never delete a newer Segment entry merely because both share
// the Run ID.
func (r *registry) RemoveSegment(id identity.RunID, segmentID identity.SegmentID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if segment, ok := r.runs[id]; ok && segment.record.SegmentID == segmentID {
		delete(r.runs, id)
	}
}

func (r *registry) Get(id identity.RunID) (liveSegment, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	segment, ok := r.runs[id]
	return segment, ok
}

func (r *registry) Running(id identity.RunID) (liveSegment, bool) {
	r.opening.RLock()
	defer r.opening.RUnlock()
	return r.Get(id)
}

// The registry publishes the executor only after its opening commits. A reader
// must not pair a new durable segment with its predecessor's cancellation.
type ControlState struct {
	Stopping   bool
	Recovering bool
}

func (c *Segments) ControlState(value run.Run) ControlState {
	if value.State() != run.Running {
		return ControlState{}
	}
	root := value.Lineage().TreeRootID(value.ID())
	live, ok := c.registry.Running(root)
	if !ok || (value.Lineage().IsRoot() && live.record.SegmentID != value.ActiveSegmentID()) {
		return ControlState{Recovering: true}
	}
	owner := live.owner
	owner.mu.Lock()
	defer owner.mu.Unlock()
	attempt := owner.childCancel
	stopping := owner.rootCancel != nil || (attempt != nil && attempt.targetRunID == value.ID() && !attempt.finished())
	return ControlState{Stopping: stopping}
}
