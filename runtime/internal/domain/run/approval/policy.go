package approval

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	ErrInvalidMode            = errors.New("approval: invalid mode")
	ErrInvalidSessionMode     = errors.New("approval: invalid session mode")
	ErrRuleConflict           = errors.New("approval: rule conflicts with an existing decision")
	ErrRuleChanged            = errors.New("approval: rule was changed or removed after it was read")
	ErrInvalidRule            = errors.New("approval: invalid rule")
	ErrSourceAuthorityChanged = errors.New("approval: source authority changed")
)

const MaximumVisibleRules = 2_048

// Values describe policy identity, not strictness order: compare named constants
// and use the behavior methods rather than ordering modes.
type Mode string

const (
	ModeSafe     Mode = "safe"
	ModeBalanced Mode = "balanced"
	ModeAuto     Mode = "auto"
	ModeYolo     Mode = "yolo"
	ModePlan     Mode = "plan"
)

func DefaultModes() []Mode {
	return []Mode{ModeSafe, ModeBalanced, ModeAuto, ModeYolo}
}

func (m Mode) ValidDefault() bool {
	return slices.Contains(DefaultModes(), m)
}

type Scope string

const (
	ScopeSession   Scope = "session"
	ScopeWorkspace Scope = "workspace"
	ScopeGlobal    Scope = "global"
)

func (Scope) JSONSchemaEnum() []string {
	return []string{string(ScopeSession), string(ScopeWorkspace), string(ScopeGlobal)}
}

func (s Scope) Valid() bool { return slices.Contains(s.JSONSchemaEnum(), string(s)) }

type Decision string

const (
	Allow Decision = "allow"
	Deny  Decision = "deny"
)

func (Decision) JSONSchemaEnum() []string { return []string{string(Allow), string(Deny)} }

func (d Decision) Valid() bool { return slices.Contains(d.JSONSchemaEnum(), string(d)) }

type Resolution struct {
	decision Decision
	scope    Scope
	reason   string
	edit     tool.Arguments
	edited   bool
}

// An explicit {} replaces the entire proposal. Store the edit by value so
// retained decisions stay immutable and compare by content across restarts.
func Resolve(decision Decision, scope Scope, edit *tool.Arguments, reason string) (Resolution, error) {
	if !decision.Valid() {
		return Resolution{}, fmt.Errorf("approval: unknown decision %q", decision)
	}
	if scope != "" && !scope.Valid() {
		return Resolution{}, fmt.Errorf("approval: unknown remember scope %q", scope)
	}
	if decision == Deny && edit != nil {
		return Resolution{}, errors.New("approval: denial cannot edit arguments")
	}
	if decision == Allow && reason != "" {
		return Resolution{}, errors.New("approval: approval cannot carry a denial reason")
	}
	if reason != strings.TrimSpace(reason) {
		return Resolution{}, errors.New("approval: denial reason has surrounding whitespace")
	}
	r := Resolution{decision: decision, scope: scope, reason: reason}
	if edit != nil {
		r.edit, r.edited = *edit, true
	}
	return r, nil
}

func (r Resolution) Decision() Decision   { return r.decision }
func (r Resolution) RememberScope() Scope { return r.scope }
func (r Resolution) Reason() string       { return r.reason }

func (r Resolution) EditedArguments() *tool.Arguments {
	if !r.edited {
		return nil
	}
	return new(r.edit)
}

func (r Resolution) EffectiveArguments(original tool.Arguments) tool.Arguments {
	if r.edited {
		return r.edit
	}
	return original
}

// RuleTarget is a rule as someone read it.
type RuleTarget struct {
	ID      string
	Version string
}

type RuleStamp struct {
	ID        string
	Version   string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type Rule struct {
	stamp    RuleStamp
	scope    RuleScope
	tool     tool.Ref
	source   framevalue.Digest
	subject  Subject
	decision Decision
}

func (r Rule) Scope() RuleScope                     { return r.scope }
func (r Rule) Tool() tool.Ref                       { return r.tool }
func (r Rule) SourceFingerprint() framevalue.Digest { return r.source }
func (r Rule) Subject() Subject                     { return r.subject }
func (r Rule) Decision() Decision                   { return r.decision }

type Query struct {
	At                time.Time
	SessionID         identity.SessionID
	WorkspaceID       string
	Tool              tool.Ref
	SourceFingerprint framevalue.Digest
	// Empty only for a declaration without arguments. Only whole-tool rules apply.
	Subject string
}

type RememberRequest struct {
	Scope             Scope
	SessionID         identity.SessionID
	WorkspaceID       string
	Tool              tool.Ref
	SourceFingerprint framevalue.Digest
	Arguments         tool.Arguments
	Decision          Decision
}
