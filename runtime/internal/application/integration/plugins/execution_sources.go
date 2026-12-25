package plugins

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framehost "github.com/Tangerg/frame/runtime/host"
)

func ReleaseEnabled(host framehost.Host, source plugin.Dependency) bool {
	record, found := host.Installation(source.InstallationID.Host())
	return found && record.Enabled && record.Release == source.Digest
}

// RequireReleasesUnder admits work that was given these releases, while its
// caller holds the Frame admission.
func RequireReleasesUnder(ctx context.Context, host framehost.Host, releases []plugin.Dependency) error {
	if err := host.Admission().CheckAdmitted(ctx); err != nil {
		return err
	}
	return requireReleases(host, releases)
}

func requireReleases(host framehost.Host, releases []plugin.Dependency) error {
	for _, release := range releases {
		if !ReleaseEnabled(host, release) {
			return fmt.Errorf("%w: installation %s no longer runs release %s", plugin.ErrStale, release.InstallationID, release.Digest)
		}
	}
	return nil
}
