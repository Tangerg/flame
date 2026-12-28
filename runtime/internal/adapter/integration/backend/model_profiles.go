package backend

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
)

type profileKey struct {
	contribution plugin.ContributionID
	provider     string
}

// ProviderProfiles returns immutable declarations owned by this instance.
// Connections and endpoint model discovery are always live.
func (l *Lease) ProviderProfiles(ctx context.Context, contribution plugin.ContributionID, ids []string) ([]modelprovider.Profile, error) {
	profiles := make([]modelprovider.Profile, 0, len(ids))
	var missing []string
	for _, id := range ids {
		if profile, ok := l.profiles.Load(profileKey{contribution, id}); ok {
			profiles = append(profiles, profile.(modelprovider.Profile))
		} else {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return profiles, nil
	}
	method, err := modelprovider.ProfilesMethod()
	if err != nil {
		return nil, err
	}
	answered, err := Invoke(ctx, l, contribution, method, modelprovider.ProfilesRequest{Providers: missing})
	if err != nil {
		return nil, err
	}
	for _, profile := range answered {
		i := slices.Index(missing, profile.ID)
		if i < 0 {
			return nil, fmt.Errorf("model providers: unexpected or repeated provider %q", profile.ID)
		}
		missing = slices.Delete(missing, i, i+1)
		if err := profile.Validate(); err != nil {
			return nil, err
		}
	}
	for _, profile := range answered {
		declared, _ := l.profiles.LoadOrStore(profileKey{contribution, profile.ID}, profile)
		profiles = append(profiles, declared.(modelprovider.Profile))
	}
	return profiles, nil
}
