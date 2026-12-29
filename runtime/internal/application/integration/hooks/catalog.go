package hooks

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

type inspector interface {
	Inspect(ctx context.Context, location session.Workspace) (Inspection, error)
}

type TrustStore interface {
	Read(ctx context.Context, repositoryID string) (Grant, error)
	Replace(ctx context.Context, repositoryID, revision, configuration string) (Grant, error)
}

type Catalog struct {
	inspector
	trust         TrustStore
	invalidations invalidation.Publish
}

var (
	ErrChanged     = errors.New("hooks: repository configuration or trust changed")
	ErrNoAuthority = errors.New("hooks: no repository rule provider")
)

// ConfigurationError carries what the provider tells the author of a rule file.
type ConfigurationError struct{ Reason string }

func (e *ConfigurationError) Error() string { return "hooks: invalid configuration: " + e.Reason }

func NewCatalog(inspector inspector, trust TrustStore, invalidations invalidation.Publish) (*Catalog, error) {
	if err := dependency.Require("hooks", dependency.Set{
		"inspector":     inspector,
		"trust store":   trust,
		"invalidations": invalidations,
	}); err != nil {
		return nil, err
	}
	return &Catalog{inspector: inspector, trust: trust, invalidations: invalidations}, nil
}

func (c *Catalog) SetRepositoryTrust(ctx context.Context, location session.Workspace, version string, trusted bool, complete operation.Reply[Inspection]) error {
	inspection, err := c.Inspect(ctx, location)
	if err != nil {
		return err
	}
	if version != inspection.Version() {
		return ErrChanged
	}
	configuration := ""
	if trusted {
		if inspection.configuration == "" {
			return ErrNoAuthority
		}
		configuration = inspection.configuration
	}
	if err := complete(ctx, func(ctx context.Context) (Inspection, error) {
		saved, err := c.trust.Replace(ctx, inspection.RepositoryID, inspection.Grant.Revision, configuration)
		if err != nil {
			return Inspection{}, err
		}
		inspection.Grant = saved
		return inspection, nil
	}); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Hooks}, invalidation.Notice{Resource: invalidation.Approvals})
	return nil
}
