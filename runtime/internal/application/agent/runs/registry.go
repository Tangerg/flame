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

// runCancellation lasts until its Run has ended, whichever Segment executes the
// Run meanwhile. The first request gives the reason and later ones join it.
type runCancellation struct {
	reason  string
	settled chan struct{}
	err     error
}

type registry struct {
	opening       sync.RWMutex
	mu            sync.Mutex
	runs          map[identity.RunID]liveSegment
	cancellations map[identity.RunID]*runCancellation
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

func (r *registry) beginCancellation(id identity.RunID, reason string) (cancellation *runCancellation, first bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if joined := r.cancellations[id]; joined != nil {
		return joined, false
	}
	cancellation = &runCancellation{reason: reason, settled: make(chan struct{})}
	r.cancellations[id] = cancellation
	return cancellation, true
}

func (r *registry) endCancellation(id identity.RunID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.cancellations, id)
}

// The cancellation of a root covers its whole tree.
func (r *registry) cancellation(id, rootID identity.RunID) (reason string, canceling bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range [...]identity.RunID{id, rootID} {
		if cancellation := r.cancellations[id]; cancellation != nil {
			return cancellation.reason, true
		}
	}
	return "", false
}

type ControlState struct {
	Stopping   bool
	Recovering bool
}

// The registry publishes the executor only after its opening commits.
func (c *Segments) ControlState(value run.Run) ControlState {
	if value.State().IsTerminal() {
		return ControlState{}
	}
	root := value.Lineage().TreeRootID(value.ID())
	_, stopping := c.registry.cancellation(value.ID(), root)
	state := ControlState{Stopping: stopping}
	if value.State() == run.Running {
		live, ok := c.registry.Running(root)
		state.Recovering = !ok || value.Lineage().IsRoot() && live.record.SegmentID != value.ActiveSegmentID()
	}
	return state
}
