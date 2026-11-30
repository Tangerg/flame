package tool

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/packages/go-sdk/background"
)

type Restrictions struct {
	allowed []background.ToolAccess
}

func NewRestrictions(access []background.ToolAccess) (Restrictions, error) {
	allowed := slices.Clone(access)
	slices.Sort(allowed)
	for index, value := range allowed {
		if !slices.Contains(value.Values(), string(value)) {
			return Restrictions{}, fmt.Errorf("unknown restricted tool access %q", value)
		}
		if index > 0 && allowed[index-1] == value {
			return Restrictions{}, fmt.Errorf("duplicate restricted tool access %q", value)
		}
	}
	return Restrictions{allowed: allowed}, nil
}

func (r Restrictions) Allows(access background.ToolAccess) bool {
	return slices.Contains(r.allowed, access)
}

func (r Restrictions) Allowed() []background.ToolAccess {
	return slices.Clone(r.allowed)
}
