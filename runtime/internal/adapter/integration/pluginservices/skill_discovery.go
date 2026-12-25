package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
)

// Discover answers no choices while no Skills provider is active.
func (s *SkillGovernance) Discover(ctx context.Context, candidates skilllearning.Candidates) (_ skilllearning.Catalog, returned error) {
	var zero skilllearning.Catalog
	method, err := skilllearning.DiscoverMethod()
	if err != nil {
		return zero, err
	}
	c := s.calls
	binding, borrowed, err := contributionSession(ctx, c.framework, c.installations, c.selections, c.backends, s.contract)
	if errors.Is(err, errInactive) {
		return zero, nil
	}
	if err != nil {
		return zero, err
	}
	defer func() { returned = errors.Join(returned, borrowed.Close()) }()
	return query(ctx, binding, borrowed, method, candidates)
}
