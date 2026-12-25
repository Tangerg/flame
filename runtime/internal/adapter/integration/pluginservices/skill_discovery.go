package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
)

// Discover answers no choices while no Skills provider is active.
func (s *SkillGovernance) Discover(ctx context.Context, candidates skillprovider.Candidates) (_ skillprovider.Catalog, returned error) {
	var zero skillprovider.Catalog
	method, err := skillprovider.DiscoverMethod()
	if err != nil {
		return zero, err
	}
	resolved, err := s.calls.role(ctx, s.contract)
	if err != nil || resolved.Availability != plugin.Available {
		return zero, err
	}
	binding, borrowed, err := s.calls.open(ctx, resolved)
	if err != nil {
		return zero, err
	}
	defer func() { returned = errors.Join(returned, borrowed.Close()) }()
	return query(ctx, binding, borrowed, method, candidates)
}
