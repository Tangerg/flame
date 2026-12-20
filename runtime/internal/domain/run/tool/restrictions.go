package tool

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/builtin"
)

// Restricted background work can use only workspace-local tools, questions
// and plans. Store the resolved allowlist so a restart cannot expand it.
type Restrictions struct {
	allowed []builtin.Name
}

func NewRestrictions(names []builtin.Name, readOnly bool) (Restrictions, error) {
	reads := []builtin.Name{builtin.Read, builtin.Glob, builtin.Grep}
	if names == nil && readOnly {
		names = reads
	}
	allowed := slices.Clone(names)
	slices.Sort(allowed)
	for i, name := range allowed {
		if i > 0 && name == allowed[i-1] {
			return Restrictions{}, fmt.Errorf("duplicate restricted tool %q", name)
		}
		if slices.Contains(reads, name) {
			continue
		}
		if !readOnly && (name == builtin.Edit || name == builtin.ApplyPatch || name == builtin.AskUser || name == builtin.SetPlan) {
			continue
		}
		return Restrictions{}, fmt.Errorf("tool %q is not available for restricted background work", name)
	}
	return Restrictions{allowed: allowed}, nil
}

func (r Restrictions) Allows(name builtin.Name) bool { return slices.Contains(r.allowed, name) }
func (r Restrictions) Allowed() []builtin.Name       { return slices.Clone(r.allowed) }
