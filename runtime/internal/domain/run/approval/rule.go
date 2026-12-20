package approval

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type ruleSet []Rule

func Decide(rules []Rule, q Query) (Decision, bool, error) {
	return ruleSet(rules).decide(q)
}

func ValidateVisibleRules(rules []Rule, sessionID identity.SessionID, workspaceID string) error {
	if len(rules) > MaximumVisibleRules {
		return fmt.Errorf(
			"approval: visible rule capacity exceeded: got %d rules, maximum %d",
			len(rules),
			MaximumVisibleRules,
		)
	}
	seen := make(map[string]struct{}, len(rules))
	for index, rule := range rules {
		if !rule.scope.kind.Valid() {
			return fmt.Errorf("%w: visible rule %d was never constructed", ErrInvalidRule, index)
		}
		if !rule.scope.visibleFrom(sessionID, workspaceID) {
			return fmt.Errorf(
				"%w: visible rule %d with scope %q and key %q is outside the requested scope",
				ErrInvalidRule,
				index,
				rule.scope.kind,
				rule.scope.key,
			)
		}
		if _, duplicate := seen[rule.ID()]; duplicate {
			return fmt.Errorf("%w: duplicate visible rule identity %q", ErrInvalidRule, rule.ID())
		}
		seen[rule.ID()] = struct{}{}
	}
	return nil
}

type RuleScope struct {
	kind Scope
	key  string
}

func globalScope() RuleScope { return RuleScope{kind: ScopeGlobal} }

func sessionScope(sessionID identity.SessionID) (RuleScope, error) {
	if err := sessionID.Validate(); err != nil {
		return RuleScope{}, fmt.Errorf("%w: session scope: %w", ErrInvalidRule, err)
	}
	return RuleScope{kind: ScopeSession, key: sessionID.String()}, nil
}

func workspaceScope(dir string) (RuleScope, error) {
	if strings.TrimSpace(dir) == "" {
		return RuleScope{}, fmt.Errorf("%w: workspace scope requires an identity", ErrInvalidRule)
	}
	return RuleScope{kind: ScopeWorkspace, key: dir}, nil
}

func RestoreRuleScope(kind Scope, key string) (RuleScope, error) {
	switch kind {
	case ScopeSession:
		sessionID, err := identity.ParseSession(key)
		if err != nil {
			return RuleScope{}, fmt.Errorf("%w: session scope: %w", ErrInvalidRule, err)
		}
		return sessionScope(sessionID)
	case ScopeWorkspace:
		return workspaceScope(key)
	case ScopeGlobal:
		if key != "" {
			return RuleScope{}, fmt.Errorf("%w: global scope cannot carry a key", ErrInvalidRule)
		}
		return globalScope(), nil
	default:
		return RuleScope{}, fmt.Errorf("%w: unknown scope %q", ErrInvalidRule, kind)
	}
}

func (s RuleScope) Kind() Scope { return s.kind }

func (s RuleScope) Key() string { return s.key }

// Empty session and workspace keys are refused so rules cannot leak across scopes.
func (s RuleScope) visibleFrom(sessionID identity.SessionID, workspaceID string) bool {
	switch s.kind {
	case ScopeSession:
		return !sessionID.IsZero() && s.key == sessionID.String()
	case ScopeWorkspace:
		return workspaceID != "" && s.key == workspaceID
	default:
		return s.kind == ScopeGlobal
	}
}

func NewRule(stamp RuleStamp, scope RuleScope, ref tool.Ref, source framevalue.Digest, subject Subject, decision Decision) (Rule, error) {
	if !scope.kind.Valid() {
		return Rule{}, fmt.Errorf("%w: scope is required", ErrInvalidRule)
	}
	if err := ref.ValidateFingerprint(source); err != nil {
		return Rule{}, fmt.Errorf("%w: %w", ErrInvalidRule, err)
	}
	if !decision.Valid() {
		return Rule{}, fmt.Errorf("%w: unknown decision %q", ErrInvalidRule, decision)
	}
	if stamp.ID == "" || stamp.Version == "" || stamp.CreatedAt.IsZero() || (!stamp.ExpiresAt.IsZero() && !stamp.ExpiresAt.After(stamp.CreatedAt)) {
		return Rule{}, fmt.Errorf("%w: invalid rule identity or lifetime", ErrInvalidRule)
	}
	if err := subject.Validate(ref.MatchField()); err != nil {
		return Rule{}, err
	}
	if scope.kind == ScopeWorkspace && subject.WorkspaceID != "" && scope.key != subject.WorkspaceID {
		return Rule{}, fmt.Errorf("%w: subject and scope name different workspaces", ErrInvalidRule)
	}
	return Rule{stamp: stamp, scope: scope, tool: ref, source: source, subject: subject, decision: decision}, nil
}

func (r Rule) specificity() [2]int {
	rank := func(order []string, value string) int { return slices.Index(order, value) + 1 }
	return [2]int{
		rank([]string{string(ScopeGlobal), string(ScopeWorkspace), string(ScopeSession)}, string(r.scope.kind)),
		rank([]string{string(SubjectAll), string(SubjectGlob), string(SubjectExact)}, string(r.subject.Type)),
	}
}

func (q Query) Validate() error {
	if err := q.Tool.ValidateFingerprint(q.SourceFingerprint); err != nil {
		return fmt.Errorf("approval: invalid query: %w", err)
	}
	return nil
}

// Equally specific disagreements resolve to Deny so a remembered deny cannot be
// canceled by a peer allow.
func (r ruleSet) decide(q Query) (Decision, bool, error) {
	if err := q.Validate(); err != nil {
		return "", false, err
	}
	if err := ValidateVisibleRules(r, q.SessionID, q.WorkspaceID); err != nil {
		return "", false, err
	}
	var best [2]int
	var verdict Decision
	conflict := false
	for _, rule := range r {
		if rule.tool != q.Tool || rule.source != q.SourceFingerprint || rule.Expired(q.At) || !rule.subject.matches(q.WorkspaceID, q.Subject) {
			continue
		}
		switch score := rule.specificity(); {
		case cmp.Or(cmp.Compare(score[0], best[0]), cmp.Compare(score[1], best[1])) > 0:
			best, verdict, conflict = score, rule.decision, false
		case score == best && rule.decision != verdict:
			conflict = true
		}
	}
	if best == ([2]int{}) {
		return "", false, nil
	}
	if conflict {
		return Deny, true, nil
	}
	return verdict, true, nil
}

func (r RememberRequest) Target() (RuleScope, error) {
	switch r.Scope {
	case ScopeSession:
		return sessionScope(r.SessionID)
	case ScopeWorkspace:
		return workspaceScope(r.WorkspaceID)
	case ScopeGlobal:
		return globalScope(), nil
	default:
		return RuleScope{}, fmt.Errorf("%w: unknown scope %q", ErrInvalidRule, r.Scope)
	}
}

func (r RememberRequest) Rule(stamp RuleStamp, subject Subject) (Rule, error) {
	scope, err := r.Target()
	if err != nil {
		return Rule{}, err
	}
	return NewRule(stamp, scope, r.Tool, r.SourceFingerprint, subject, r.Decision)
}

func (r Rule) ID() string       { return r.stamp.ID }
func (r Rule) Stamp() RuleStamp { return r.stamp }
func (r Rule) Expired(now time.Time) bool {
	return !r.stamp.ExpiresAt.IsZero() && !r.stamp.ExpiresAt.After(now)
}
func (r Rule) Selector() string {
	return identity.DigestStrings(string(r.scope.kind), r.scope.key, r.tool.String(), r.tool.Fingerprint(r.source).String(), string(r.subject.Type), r.subject.WorkspaceID, r.subject.Value).String()
}

type RuleReview struct {
	Candidate Rule
	Version   string
	Conflicts []string
}

// The unique selector identifies the stored rule. Reusing the same decision
// must refer to that rule in both the receipt and the historical resolution.
func (r *RuleReview) Compare(visible []Rule) {
	for _, prior := range visible {
		if prior.Selector() != r.Candidate.Selector() {
			continue
		}
		if prior.Decision() != r.Candidate.Decision() || !prior.Stamp().ExpiresAt.IsZero() {
			r.Conflicts = append(r.Conflicts, prior.ID())
		} else {
			r.Candidate = prior
		}
	}
}
