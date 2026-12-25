package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
)

// Discover answers no choices while no Skills provider is active.
func (s *SkillGovernance) Discover(ctx context.Context, candidates skillprovider.Candidates) (_ skillprovider.Catalog, returned error) {
	var zero skillprovider.Catalog
	method, err := skillprovider.DiscoverMethod()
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
