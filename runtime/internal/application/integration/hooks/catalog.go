package hooks

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"

	"github.com/samber/lo"
)

type roots interface {
	ResolveRoot(cwd string) (string, error)
}

type Inspector interface {
	Inspect(ctx context.Context, cwd string) (Inspection, error)
}

type TrustStore interface {
	Read(ctx context.Context, repositoryID string) (Grant, error)
	Replace(ctx context.Context, repositoryID, revision, configuration string) (Grant, error)
}

type Catalog struct {
	roots         roots
	inspector     Inspector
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

func NewCatalog(roots roots, inspector Inspector, trust TrustStore, invalidations invalidation.Publish) (*Catalog, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{name: "root resolver", value: roots},
		{name: "inspector", value: inspector},
		{name: "trust store", value: trust},
		{name: "invalidations", value: invalidations},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("hooks: %s is required", required.name)
		}
	}
	return &Catalog{roots: roots, inspector: inspector, trust: trust, invalidations: invalidations}, nil
}

func (h *Catalog) Inspect(ctx context.Context, cwd string) (Inspection, error) {
	root, err := h.roots.ResolveRoot(cwd)
	if err != nil {
		return Inspection{}, err
	}
	return h.inspector.Inspect(ctx, root)
}

func (h *Catalog) SetRepositoryTrust(ctx context.Context, cwd, workspaceID, version string, trusted bool, complete operation.Reply[Inspection]) error {
	inspection, err := h.Inspect(ctx, cwd)
	if err != nil {
		return err
	}
	if workspaceID != inspection.WorkspaceID || version != inspection.Version() {
		return ErrChanged
	}
	configuration := ""
	if trusted {
		if inspection.configuration == "" {
			return ErrNoAuthority
		}
		configuration = inspection.configuration
	}
	if err := complete(ctx, func(tx context.Context) (Inspection, error) {
		saved, err := h.trust.Replace(tx, inspection.RepositoryID, inspection.Grant.Revision, configuration)
		if err != nil {
			return Inspection{}, err
		}
		inspection.Grant = saved
		return inspection, nil
	}); err != nil {
		return err
	}
	h.invalidations.Notify(invalidation.Notice{Resource: invalidation.Hooks}, invalidation.Notice{Resource: invalidation.Approvals})
	return nil
}
