package ownership

import (
	"context"
	"errors"
	"sync"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/frame/sdk/go"
)

type Gate struct {
	mu                sync.Mutex
	claims            map[identity.SessionID]*sessionClaim
	treeMutations     map[string]treeMutationKind
	workspaceBindings map[*workspaceBinding]struct{}
	changed           chan struct{}
	// recoveryDeferred holds Sessions recovery skipped because another owner
	// held them or a workspace rollback fenced them; their next release by a
	// non-recovery owner makes recovery due.
	recoveryDeferred map[identity.SessionID]struct{}
	recoveryDue      chan struct{}
	resolveTree      func(string) (string, error)
	treesOverlap     func(string, string) (bool, error)
	settleRetirement func(context.Context, identity.SessionID) error
	rollbackPending  func(context.Context, identity.SessionID) (bool, error)
}

type GateConfig struct {
	ResolveTree              func(string) (string, error)
	TreesOverlap             func(string, string) (bool, error)
	SettleRetirement         func(context.Context, identity.SessionID) error
	WorkspaceRollbackPending func(context.Context, identity.SessionID) (bool, error)
}

func NewGate(cfg GateConfig) (*Gate, error) {
	if cfg.ResolveTree == nil {
		return nil, errors.New("session admission: working-tree resolver is required")
	}
	if cfg.TreesOverlap == nil {
		return nil, errors.New("session admission: working-tree comparison is required")
	}
	if cfg.SettleRetirement == nil {
		return nil, errors.New("session admission: resource retirement settlement is required")
	}
	if cfg.WorkspaceRollbackPending == nil {
		return nil, errors.New("session admission: workspace rollback fence is required")
	}
	return &Gate{
		resolveTree:       cfg.ResolveTree,
		treesOverlap:      cfg.TreesOverlap,
		settleRetirement:  cfg.SettleRetirement,
		rollbackPending:   cfg.WorkspaceRollbackPending,
		claims:            make(map[identity.SessionID]*sessionClaim),
		treeMutations:     make(map[string]treeMutationKind),
		workspaceBindings: make(map[*workspaceBinding]struct{}),
		changed:           make(chan struct{}),
		recoveryDeferred:  make(map[identity.SessionID]struct{}),
		recoveryDue:       make(chan struct{}, 1),
	}, nil
}

// ReportUnsettled makes ownership recovery due: an owner gave up its Session
// without settling its Run.
func (g *Gate) ReportUnsettled() {
	select {
	case g.recoveryDue <- struct{}{}:
	default:
	}
}

type sessionClaimKind uint8

const (
	sessionMutation sessionClaimKind = iota
	sessionRecovery
	runOpening
	runActive
	runSettling
)

type sessionClaim struct {
	gate *Gate
	id   identity.SessionID
	kind sessionClaimKind
	cwd  string
}

func (g *Gate) claimLocked(id identity.SessionID, kind sessionClaimKind, cwd string) *sessionClaim {
	claim := &sessionClaim{gate: g, id: id, kind: kind, cwd: cwd}
	g.claims[id] = claim
	return claim
}

func (c *sessionClaim) release() {
	c.gate.mu.Lock()
	defer c.gate.mu.Unlock()
	c.releaseLocked()
}

func (c *sessionClaim) releaseLocked() {
	g := c.gate
	if g.claims[c.id] != c {
		return
	}
	delete(g.claims, c.id)
	// A fenced Session must not make recovery request its own next pass.
	if _, deferred := g.recoveryDeferred[c.id]; deferred && c.kind != sessionRecovery {
		delete(g.recoveryDeferred, c.id)
		g.ReportUnsettled()
	}
	g.notifyLocked()
}

type treeMutationKind uint8

const (
	treeEdit treeMutationKind = iota
	treeRemoval
)

type workspaceBinding struct {
	cwd string
}

type RunAdmission struct {
	claim *sessionClaim
}

// Admit transfers the opening claim to the Segment. A deferred Discard
// from its caller can no longer release the Session or its working tree.
func (r RunAdmission) Admit(id identity.SessionID) {
	c := r.claim
	c.gate.mu.Lock()
	defer c.gate.mu.Unlock()
	if c.gate.claims[id] != c || c.kind != runOpening {
		panic("session admission: committed opening without its pending claim")
	}
	c.kind = runActive
	// A cancellation that lost its Run to this opening looks for it again.
	c.gate.notifyLocked()
}

func (r RunAdmission) Discard() {
	c := r.claim
	if c == nil {
		return
	}
	c.gate.mu.Lock()
	defer c.gate.mu.Unlock()
	if c.kind == runOpening {
		c.releaseLocked()
	}
}

// BeginSettlement precedes the write that can make an idle or waiting
// Session visible. The Segment still owns its final checkpoint until Finish.
func (r RunAdmission) BeginSettlement() {
	c := r.claim
	c.gate.mu.Lock()
	defer c.gate.mu.Unlock()
	if c.kind == runActive {
		c.kind = runSettling
	}
}

func (r RunAdmission) Finish() {
	r.claim.release()
}

// WaitForSettlement observes the same checkpoint fence as a following
// foreground mutation, without taking a write claim.
func (g *Gate) WaitForSettlement(ctx context.Context, id identity.SessionID) error {
	if err := g.lockForegroundSession(ctx, id); err != nil {
		return err
	}
	g.mu.Unlock()
	return nil
}

func (g *Gate) AcquireSession(ctx context.Context, sessionID identity.SessionID) (release func(), ok bool, err error) {
	release, ok, err = g.acquireForegroundSession(ctx, sessionID)
	if err != nil || !ok {
		return nil, false, err
	}
	return g.checkRollbackFence(ctx, sessionID, release)
}

func (g *Gate) AcquireWorkspaceRollback(ctx context.Context, sessionID identity.SessionID) (release func(), ok bool, err error) {
	return g.acquireForegroundSession(ctx, sessionID)
}

func (g *Gate) acquireForegroundSession(ctx context.Context, sessionID identity.SessionID) (release func(), ok bool, err error) {
	if err := g.lockForegroundSession(ctx, sessionID); err != nil {
		return nil, false, err
	}
	release, ok, err = g.acquireSessionLocked(sessionID, sessionMutation)
	g.mu.Unlock()
	if err != nil || !ok {
		return nil, false, err
	}
	if err := errors.Join(g.settleRetirement(ctx, sessionID), frame.ContextError(ctx)); err != nil {
		release()
		return nil, false, err
	}
	return release, true, nil
}

func (g *Gate) AcquireRecoverySession(ctx context.Context, sessionID identity.SessionID) (release func(), ok bool, err error) {
	g.mu.Lock()
	release, ok, err = g.acquireSessionLocked(sessionID, sessionRecovery)
	if err == nil && !ok {
		g.recoveryDeferred[sessionID] = struct{}{}
	}
	g.mu.Unlock()
	if err != nil || !ok {
		return nil, false, err
	}
	pending, err := g.rollbackPending(ctx, sessionID)
	if err != nil || pending {
		// Deferring while the claim is held keeps the rollback from settling
		// between this check and the deferral.
		if pending {
			g.mu.Lock()
			g.recoveryDeferred[sessionID] = struct{}{}
			g.mu.Unlock()
		}
		release()
		return nil, false, err
	}
	return release, true, nil
}

func (g *Gate) checkRollbackFence(ctx context.Context, sessionID identity.SessionID, release func()) (func(), bool, error) {
	pending, err := g.rollbackPending(ctx, sessionID)
	if err != nil || pending {
		release()
		return nil, false, err
	}
	return release, true, nil
}

func (g *Gate) acquireSessionLocked(sessionID identity.SessionID, kind sessionClaimKind) (release func(), ok bool, err error) {
	if sessionID.IsZero() {
		return nil, false, errors.New("session admission: session identity is required")
	}
	if g.claims[sessionID] != nil {
		return nil, false, nil
	}
	claim := g.claimLocked(sessionID, kind, "")
	return claim.release, true, nil
}

func (g *Gate) AcquireRun(ctx context.Context, sessionID identity.SessionID, cwd string) (RunAdmission, bool, error) {
	if sessionID.IsZero() {
		return RunAdmission{}, false, errors.New("session admission: session identity is required")
	}
	if err := frame.ContextError(ctx); err != nil {
		return RunAdmission{}, false, err
	}
	if cwd != "" {
		var err error
		cwd, err = g.resolveTree(cwd)
		if err != nil {
			return RunAdmission{}, false, err
		}
	}
	if err := g.lockForegroundSession(ctx, sessionID); err != nil {
		return RunAdmission{}, false, err
	}
	admission, ok, err := g.acquireRunLocked(sessionID, cwd)
	g.mu.Unlock()
	if err != nil || !ok {
		return RunAdmission{}, false, err
	}
	if err := errors.Join(g.settleRetirement(ctx, sessionID), frame.ContextError(ctx)); err != nil {
		admission.Discard()
		return RunAdmission{}, false, err
	}
	return admission, true, nil
}

func (g *Gate) acquireRunLocked(sessionID identity.SessionID, cwd string) (RunAdmission, bool, error) {
	if ready, err := g.runStartableLocked(sessionID, cwd); err != nil || !ready {
		return RunAdmission{}, false, err
	}
	return RunAdmission{claim: g.claimLocked(sessionID, runOpening, cwd)}, true, nil
}

func (g *Gate) AcquireWorkspaceBinding(cwd string) (release func(), ok bool, err error) {
	cwd, err = g.resolveTree(cwd)
	if err != nil {
		return nil, false, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for tree, kind := range g.treeMutations {
		if kind != treeRemoval {
			continue
		}
		if overlaps, err := g.treesOverlap(tree, cwd); err != nil || overlaps {
			return nil, false, err
		}
	}
	binding := &workspaceBinding{cwd: cwd}
	g.workspaceBindings[binding] = struct{}{}
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.workspaceBindings, binding)
	}, true, nil
}

func (g *Gate) AcquireWorkingTreeMutation(cwd string) (release func(), ok bool, err error) {
	if cwd == "" {
		return func() {}, true, nil
	}
	return g.acquireTreeMutation(cwd, treeEdit)
}

func (g *Gate) AcquireWorkingTreeRemoval(cwd string) (release func(), ok bool, err error) {
	return g.acquireTreeMutation(cwd, treeRemoval)
}

func (g *Gate) acquireTreeMutation(cwd string, kind treeMutationKind) (release func(), ok bool, err error) {
	cwd, err = g.resolveTree(cwd)
	if err != nil {
		return nil, false, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if busy, err := g.treeMutationLocked(cwd); err != nil || busy {
		return nil, false, err
	}
	if busy, err := g.treeReservedLocked(cwd); err != nil || busy {
		return nil, false, err
	}
	if kind == treeRemoval {
		for binding := range g.workspaceBindings {
			if overlaps, err := g.treesOverlap(cwd, binding.cwd); err != nil || overlaps {
				return nil, false, err
			}
		}
	}
	g.treeMutations[cwd] = kind
	return sync.OnceFunc(func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.treeMutations, cwd)
		g.notifyLocked()
	}), true, nil
}

func (g *Gate) Changes() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.changed
}

// Callers must acquire admission before acting because the probe holds no reservation.
func (g *Gate) RunStartable(sessionID identity.SessionID, cwd string) (bool, error) {
	if cwd != "" {
		var err error
		cwd, err = g.resolveTree(cwd)
		if err != nil {
			return false, err
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.runStartableLocked(sessionID, cwd)
}

func (g *Gate) runStartableLocked(sessionID identity.SessionID, cwd string) (bool, error) {
	if g.claims[sessionID] != nil {
		return false, nil
	}
	busy, err := g.treeMutationLocked(cwd)
	return !busy && err == nil, err
}

// Successful return transfers the locked Gate to the foreground admission. The
// recheck and reservation share that lock, so another probe cannot slip between them.
func (g *Gate) lockForegroundSession(ctx context.Context, sessionID identity.SessionID) error {
	for {
		g.mu.Lock()
		if err := frame.ContextError(ctx); err != nil {
			g.mu.Unlock()
			return err
		}
		claim := g.claims[sessionID]
		if claim == nil || (claim.kind != sessionRecovery && claim.kind != runSettling) {
			return nil
		}
		changed := g.changed
		g.mu.Unlock()
		select {
		case <-ctx.Done():
			return frame.ContextError(ctx)
		case <-changed:
		}
	}
}

func (g *Gate) treeMutationLocked(cwd string) (bool, error) {
	if cwd == "" {
		return false, nil
	}
	for tree := range g.treeMutations {
		if overlaps, err := g.treesOverlap(tree, cwd); err != nil || overlaps {
			return overlaps, err
		}
	}
	return false, nil
}

func (g *Gate) treeReservedLocked(cwd string) (bool, error) {
	for _, run := range g.claims {
		if run.cwd == "" {
			continue
		}
		if overlaps, err := g.treesOverlap(run.cwd, cwd); err != nil || overlaps {
			return overlaps, err
		}
	}
	return false, nil
}

func (g *Gate) notifyLocked() {
	close(g.changed)
	g.changed = make(chan struct{})
}
