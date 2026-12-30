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
func (r *registry) reserve(routes *executorRoutes, cancel context.CancelFunc) (*runTreeOwner, error) {
	root := routes.root.runID
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.owners[root] != nil {
		return nil, fmt.Errorf("runs: run %q already has an active segment", root)
	}
	owner := &runTreeOwner{
		registry: r, routes: routes, cancel: cancel,
		done:       make(chan struct{}),
		activation: segmentActivation{done: make(chan struct{})},
	}
	r.owners[root] = owner
	return owner, nil
}

func (r *registry) remove(owner *runTreeOwner) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.owners[owner.routes.root.runID] == owner {
		delete(r.owners, owner.routes.root.runID)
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

func (r *registry) cancellation(id, rootID identity.RunID) *Cancellation {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cancellationLocked(id, rootID)
}

type ControlState struct {
	Stopping   bool
	Recovering bool
}

func (s *Segments) ControlState(value run.Run) ControlState {
	if value.State().IsTerminal() {
		return ControlState{}
	}
	return s.controlState(value.ID(), value.RootID(), value.ActiveSegmentID())
}

func (s *Segments) RootControlState(root ActiveRoot) ControlState {
	return s.controlState(root.ID, root.ID, root.SegmentID)
}

func (s *Segments) controlState(id, root identity.RunID, segment identity.SegmentID) ControlState {
	registry := &s.registry
	registry.mu.Lock()
	defer registry.mu.Unlock()
	return registry.controlStateLocked(id, root, segment)
}

// ObserveControls captures all live Runs in one read of the registry.
// In particular a root stop cannot split a tree across two observations.
func (s *Segments) ObserveControls(active []*run.Run) map[identity.RunID]ControlState {
	if len(active) == 0 {
		return nil
	}
	states := make(map[identity.RunID]ControlState, len(active))
	registry := &s.registry
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for _, v := range active {
		states[v.ID()] = registry.controlStateLocked(v.ID(), v.RootID(), v.ActiveSegmentID())
	}
	return states
}

func (r *registry) controlStateLocked(id, root identity.RunID, segment identity.SegmentID) ControlState {
	state := ControlState{Stopping: r.cancellationLocked(id, root) != nil}
	if !segment.IsZero() {
		owner := r.owners[root]
		state.Recovering = owner == nil || id == root && owner.routes.root.segmentID != segment
	}
	return state
}
