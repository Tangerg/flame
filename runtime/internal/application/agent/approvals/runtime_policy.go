package approvals

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

func NewRuntimePolicy(
	subjectKey [32]byte,
	initialDefault approval.Mode,
	store RuleStore,
	modeStore modeStore,
	sessions SessionLookup,
	authorities sourceAuthorities,
	transact func(context.Context, func(context.Context) error) error,
	invalidations invalidation.Publish,
) (*RuntimePolicy, error) {
	if subjectKey == ([32]byte{}) {
		return nil, errors.New("approvals: subject key is required")
	}
	if !initialDefault.ValidDefault() {
		return nil, fmt.Errorf("%w: %q", approval.ErrInvalidMode, initialDefault)
	}
	for _, required := range []struct {
		name  string
		value any
	}{
		{"source authorities", authorities}, {"rule store", store}, {"session mode store", modeStore}, {"session lookup", sessions}, {"transaction", transact}, {"invalidations", invalidations},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("approvals: %s is required", required.name)
		}
	}
	return &RuntimePolicy{
		subjectKey: subjectKey, initialDefault: initialDefault, authorities: authorities, store: store,
		modeStore: modeStore, sessions: sessions, transact: transact, invalidations: invalidations,
	}, nil
}

type modeStore interface {
	Policy(context.Context, identity.SessionID) (Policy, error)
	InPlanMode(ctx context.Context, sessionID identity.SessionID) (bool, error)
	SetDefaultMode(ctx context.Context, mode approval.Mode) error
	StartPlanMode(ctx context.Context, sessionID identity.SessionID) (changed bool, err error)
	ClearPlanMode(ctx context.Context, sessionID identity.SessionID) (changed bool, err error)
	EndPlanMode(ctx context.Context, sessionID identity.SessionID, revision uint64) (changed bool, err error)
}

type RuntimePolicy struct {
	subjectKey     [32]byte
	initialDefault approval.Mode
	authorities    sourceAuthorities
	modeStore      modeStore
	store          RuleStore
	sessions       SessionLookup
	transact       func(context.Context, func(context.Context) error) error
	invalidations  invalidation.Publish
}

var ErrVersionConflict = errors.New("approval policy changed after review")

type Policy struct {
	Mode        approval.Mode
	Version     string
	PlanOnly    bool
	PlanVersion string
}

func (p Policy) EffectiveMode() approval.Mode {
	if p.PlanOnly {
		return approval.ModePlan
	}
	return p.Mode
}

func (r *RuntimePolicy) Policy(ctx context.Context, id identity.SessionID) (Policy, error) {
	if !id.IsZero() {
		if err := id.Validate(); err != nil {
			return Policy{}, fmt.Errorf("%w: %w", approval.ErrInvalidSessionMode, err)
		}
	}
	current, err := r.modeStore.Policy(ctx, id)
	if err != nil {
		return Policy{}, err
	}
	return r.Resolve(current), nil
}

func (r *RuntimePolicy) Resolve(current Policy) Policy {
	if current.Mode == "" {
		current.Mode = r.initialDefault
		current.Version += "." + string(current.Mode)
	}
	return current
}

func (r *RuntimePolicy) Mode(ctx context.Context, id identity.SessionID) (approval.Mode, error) {
	policy, err := r.Policy(ctx, id)
	if err != nil {
		return "", err
	}
	return policy.EffectiveMode(), nil
}

func (r *RuntimePolicy) InPlanMode(ctx context.Context, id identity.SessionID) (bool, error) {
	return r.modeStore.InPlanMode(ctx, id)
}

func (r *RuntimePolicy) SetDefaultMode(ctx context.Context, version string, mode approval.Mode, complete operation.Reply[Policy]) error {
	if !mode.ValidDefault() {
		return fmt.Errorf("%w: %q", approval.ErrInvalidMode, mode)
	}
	return r.changeMode(ctx, identity.SessionID{}, version, complete, func(tx context.Context) error { return r.modeStore.SetDefaultMode(tx, mode) })
}

// Manual changes cannot release the read-only gate under a running tool or a
// pending plan review. The agent's exit path still requires the approved revision.
func (r *RuntimePolicy) SetPlanMode(ctx context.Context, id identity.SessionID, version string, enabled bool,
	claimIdle func(context.Context, identity.SessionID) (func(), error), complete operation.Reply[Policy]) error {
	release, err := claimIdle(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	change := r.modeStore.ClearPlanMode
	if enabled {
		change = r.modeStore.StartPlanMode
	}
	return r.changeMode(ctx, id, version, complete, func(tx context.Context) error {
		_, err := change(tx, id)
		return err
	})
}

func (r *RuntimePolicy) changeMode(ctx context.Context, id identity.SessionID, version string, complete operation.Reply[Policy], apply func(context.Context) error) error {
	err := complete(ctx, func(ctx context.Context) (Policy, error) {
		var next Policy
		err := r.transact(ctx, func(tx context.Context) error {
			current, err := r.Policy(tx, id)
			if err != nil {
				return err
			}
			expected := current.Version
			if !id.IsZero() {
				expected = current.PlanVersion
			}
			if expected != version {
				return ErrVersionConflict
			}
			if err := apply(tx); err != nil {
				return err
			}
			next, err = r.Policy(tx, id)
			return err
		})
		return next, err
	})
	if err == nil {
		if id.IsZero() {
			r.invalidations.Notify(invalidation.Notice{Resource: invalidation.Approvals})
		} else {
			r.planModeChanged(id)
		}
	}
	return err
}

func (r *RuntimePolicy) planModeChanged(id identity.SessionID) {
	r.invalidations.Notify(invalidation.InSession(invalidation.Approvals, id), invalidation.InSession(invalidation.Plan, id))
}

func (r *RuntimePolicy) EnterPlanMode(ctx context.Context, sessionID identity.SessionID) (changed bool, err error) {
	if parseErr := sessionID.Validate(); parseErr != nil {
		return false, fmt.Errorf("%w: %w", approval.ErrInvalidSessionMode, parseErr)
	}
	changed, err = r.modeStore.StartPlanMode(ctx, sessionID)
	if err == nil && changed {
		r.planModeChanged(sessionID)
	}
	return changed, err
}

// ExitPlanMode releases the read-only gate for the Plan revision the user
// approved, and for no later one.
func (r *RuntimePolicy) ExitPlanMode(ctx context.Context, sessionID identity.SessionID, revision uint64) (restored approval.Mode, changed bool, err error) {
	return r.releasePlanMode(ctx, sessionID, func(ctx context.Context, id identity.SessionID) (bool, error) {
		return r.modeStore.EndPlanMode(ctx, id, revision)
	})
}

// LeavePlanMode releases the gate on the user's word alone.
func (r *RuntimePolicy) LeavePlanMode(ctx context.Context, sessionID identity.SessionID) (restored approval.Mode, changed bool, err error) {
	return r.releasePlanMode(ctx, sessionID, r.modeStore.ClearPlanMode)
}

func (r *RuntimePolicy) releasePlanMode(ctx context.Context, sessionID identity.SessionID, release func(context.Context, identity.SessionID) (bool, error)) (restored approval.Mode, changed bool, err error) {
	if parseErr := sessionID.Validate(); parseErr != nil {
		return "", false, fmt.Errorf("%w: %w", approval.ErrInvalidSessionMode, parseErr)
	}
	changed, err = release(ctx, sessionID)
	if err != nil {
		return "", false, err
	}
	if changed {
		r.planModeChanged(sessionID)
	}
	restored, err = r.Mode(ctx, sessionID)
	return restored, changed, err
}

func (r *RuntimePolicy) Decide(ctx context.Context, q approval.Query) (approval.Decision, bool, error) {
	if err := q.Validate(); err != nil {
		return "", false, err
	}
	if current, err := r.current(ctx, q.Tool); err != nil || !current {
		return "", false, err
	}
	if !q.SessionID.IsZero() {
		sess, err := r.sessions.Get(ctx, q.SessionID)
		if err != nil {
			return "", false, err
		}
		q.WorkspaceID = sess.Workspace().ID()
	}
	q.At = time.Now().UTC()
	q.Subject = r.matchValue(q.Tool.Ref, q.Subject)
	candidates, err := r.visibleRules(ctx, q.SessionID, q.WorkspaceID)
	if err != nil {
		return "", false, err
	}
	d, ok, err := approval.Decide(candidates, q)
	if err != nil {
		return "", false, err
	}
	return d, ok, nil
}

// current reports whether the source of the Tool still is what a person decided
// about.
func (r *RuntimePolicy) current(ctx context.Context, decided tool.Identity) (bool, error) {
	authority, found, err := r.authorities.Authority(ctx, decided.Ref.Source())
	return found && authority == decided.Authority, err
}

func (r *RuntimePolicy) CheckSource(ctx context.Context, decided tool.Identity) error {
	current, err := r.current(ctx, decided)
	if err == nil && !current {
		err = approval.ErrSourceAuthorityChanged
	}
	return err
}

func (r *RuntimePolicy) PrepareRule(ctx context.Context, req approval.RememberRequest) (approval.RuleReview, error) {
	value, err := req.Tool.Ref.ApprovalSubject(req.Arguments)
	if err != nil {
		return approval.RuleReview{}, err
	}
	candidate, err := req.Rule(newStamp(), r.InvocationSubject(req.Tool.Ref, req.WorkspaceID, value))
	if err != nil {
		return approval.RuleReview{}, err
	}
	if err := r.CheckSource(ctx, req.Tool); err != nil {
		return approval.RuleReview{}, err
	}
	rules, err := r.visibleRules(ctx, req.SessionID, req.WorkspaceID)
	if err != nil {
		return approval.RuleReview{}, err
	}
	result := approval.RuleReview{Candidate: candidate}
	result.Compare(rules)
	return result, nil
}

func newStamp() approval.RuleStamp {
	return approval.RuleStamp{ID: "rule_" + rand.Text(), Version: rand.Text(), CreatedAt: time.Now().UTC()}
}

// A remembered arguments comparison must not become a readable copy of a
// tool invocation or enable a dictionary lookup of its secret fields.
func (r *RuntimePolicy) matchValue(ref tool.Ref, value string) string {
	if value == "" || ref.MatchField() != tool.MatchArguments {
		return value
	}
	mac := hmac.New(sha256.New, r.subjectKey[:])
	mac.Write([]byte("approval.arguments\x00" + ref.String() + "\x00" + value))
	return hex.EncodeToString(mac.Sum(nil))
}

func (r *RuntimePolicy) InvocationSubject(ref tool.Ref, workspaceID, value string) approval.Subject {
	subject := approval.Subject{Type: approval.SubjectExact, Value: r.matchValue(ref, value)}
	switch ref.MatchField() {
	case tool.MatchCommand, tool.MatchPath:
		subject.WorkspaceID = workspaceID
	}
	return subject
}

// sourceAuthorities says what a source is now. A source that is gone is not
// found.
type sourceAuthorities interface {
	Authority(context.Context, tool.Source) (authority framevalue.Digest, found bool, err error)
}

type RuleView struct {
	approval.Rule
	Stale bool
}

func (r *RuntimePolicy) ListRules(ctx context.Context, id identity.SessionID, workspaceID string) ([]RuleView, error) {
	if !id.IsZero() {
		sess, err := r.sessions.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if workspaceID != "" && sess.Workspace().ID() != workspaceID {
			return nil, approval.ErrInvalidRule
		}
		workspaceID = sess.Workspace().ID()
	}
	rules, err := r.visibleRules(ctx, id, workspaceID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	views := make([]RuleView, len(rules))
	type standing struct {
		authority framevalue.Digest
		found     bool
	}
	sources := make(map[tool.Source]standing)
	for index, rule := range rules {
		covered := rule.Tool()
		source := covered.Ref.Source()
		current, asked := sources[source]
		if !asked {
			current.authority, current.found, err = r.authorities.Authority(ctx, source)
			if err != nil {
				return nil, err
			}
			sources[source] = current
		}
		views[index] = RuleView{Rule: rule, Stale: !current.found || current.authority != covered.Authority || rule.Expired(now)}
	}
	return views, nil
}

func (r *RuntimePolicy) PutRule(ctx context.Context, change RuleChange, complete operation.Reply[RuleView]) error {
	if err := r.CheckSource(ctx, change.Tool); err != nil {
		return err
	}
	err := complete(ctx, func(tx context.Context) (RuleView, error) {
		if change.Scope.Kind() == approval.ScopeSession {
			id, err := identity.ParseSession(change.Scope.Key())
			if err != nil {
				return RuleView{}, approval.ErrInvalidRule
			}
			sess, err := r.sessions.Get(tx, id)
			if err != nil {
				return RuleView{}, err
			}
			if w := change.Subject.WorkspaceID; w != "" && w != sess.Workspace().ID() {
				return RuleView{}, approval.ErrInvalidRule
			}
		}
		stamp := newStamp()
		if prior := change.Replaces; prior != (approval.RuleTarget{}) {
			createdAt, err := r.store.Remove(tx, prior)
			if err != nil {
				return RuleView{}, err
			}
			stamp.ID, stamp.CreatedAt = prior.ID, createdAt
		}
		if !change.ExpiresAt.IsZero() && !change.ExpiresAt.After(time.Now()) {
			return RuleView{}, approval.ErrInvalidRule
		}
		stamp.ExpiresAt = change.ExpiresAt.UTC()
		rule, err := approval.NewRule(stamp, change.Scope, change.Tool, change.Subject, change.Decision)
		if err != nil {
			return RuleView{}, err
		}
		return RuleView{Rule: rule}, r.store.Add(tx, rule)
	})
	if err == nil {
		r.invalidations.Notify(invalidation.Notice{Resource: invalidation.Approvals})
	}
	return err
}

func (r *RuntimePolicy) visibleRules(ctx context.Context, sessionID identity.SessionID, workspaceID string) ([]approval.Rule, error) {
	rules, err := r.store.Visible(ctx, sessionID, workspaceID, approval.MaximumVisibleRules+1)
	if err != nil {
		return nil, err
	}
	if err := approval.ValidateVisibleRules(rules, sessionID, workspaceID); err != nil {
		return nil, err
	}
	return rules, nil
}

func (r *RuntimePolicy) RemoveRule(ctx context.Context, target approval.RuleTarget, complete operation.Reply[time.Time]) error {
	err := complete(ctx, func(tx context.Context) (time.Time, error) {
		if _, err := r.store.Remove(tx, target); err != nil {
			return time.Time{}, err
		}
		return time.Now().UTC(), nil
	})
	if err == nil {
		r.invalidations.Notify(invalidation.Notice{Resource: invalidation.Approvals})
	}
	return err
}
