package runs

import (
	"context"
	"fmt"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// Cancellation lasts until its Run has ended, whichever Segment executes the
// Run meanwhile. The first request gives the reason and later ones join it.
type Cancellation struct {
	reason  string
	settled chan struct{}
	err     error
}

func (c *Cancellation) Wait(ctx context.Context) error {
	select {
	case <-c.settled:
		return c.err
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

type registry struct {
	mu            sync.Mutex
	owners        map[identity.RunID]*runTreeOwner
	cancellations map[identity.RunID]*Cancellation
}

// Reserve the owner before a reader can see the committed Segment. Only
// commands that need its executor wait for activation.
func (r *registry) reserve(root identity.RunID, segment identity.SegmentID, cancel context.CancelFunc) (*runTreeOwner, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.owners[root] != nil {
		return nil, fmt.Errorf("runs: Run %q already has an active Segment", root)
	}
	owner := &runTreeOwner{
		registry: r, rootRunID: root, segmentID: segment, cancel: cancel,
		done:       make(chan struct{}),
		endings:    make(map[identity.RunID]*runEnding),
		activation: segmentActivation{done: make(chan struct{})},
	}
	r.owners[root] = owner
	return owner, nil
}

func (r *registry) remove(owner *runTreeOwner) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.owners[owner.rootRunID] == owner {
		delete(r.owners, owner.rootRunID)
	}
}

func (r *registry) owner(root identity.RunID) *runTreeOwner {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.owners[root]
}

func (r *registry) beginCancellation(id identity.RunID, reason string) (cancellation *Cancellation, first bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if joined := r.cancellations[id]; joined != nil {
		return joined, false
	}
	cancellation = &Cancellation{reason: reason, settled: make(chan struct{})}
	r.cancellations[id] = cancellation
	return cancellation, true
}

func (r *registry) endCancellation(id identity.RunID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.cancellations, id)
}

// A cancellation of the root covers its whole tree.
func (r *registry) cancellationLocked(id, rootID identity.RunID) *Cancellation {
	if own := r.cancellations[id]; own != nil {
		return own
	}
	return r.cancellations[rootID]
}

func (r *registry) cancellation(id, rootID identity.RunID) (reason string, canceling bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if stop := r.cancellationLocked(id, rootID); stop != nil {
		return stop.reason, true
	}
	return "", false
}

type ControlState struct {
	Stopping   bool
	Recovering bool
}

func (c *Segments) ControlState(value run.Run) ControlState {
	if value.State().IsTerminal() {
		return ControlState{}
	}
	return c.controlState(value.ID(), value.Lineage().TreeRootID(value.ID()), value.ActiveSegmentID())
}

func (c *Segments) RootControlState(root ActiveRoot) ControlState {
	return c.controlState(root.ID, root.ID, root.SegmentID)
}

func (c *Segments) controlState(id, root identity.RunID, segment identity.SegmentID) ControlState {
	registry := &c.registry
	registry.mu.Lock()
	defer registry.mu.Unlock()
	state := ControlState{Stopping: registry.cancellationLocked(id, root) != nil}
	if !segment.IsZero() {
		owner := registry.owners[root]
		state.Recovering = owner == nil || id == root && owner.segmentID != segment
	}
	return state
}
