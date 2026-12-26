package plugins

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

type CatalogEntry struct {
	Source        plugin.PackageSource
	Name, Version string
	Label         plugin.Label
}

type PackageInput struct {
	Source  plugin.PackageSource
	Archive []byte
}

type Catalogs interface {
	DistributionTarget(string) (CatalogEntry, bool)
	Trusted(string) bool
	Entries(context.Context, string) ([]CatalogEntry, error)
	Acquire(context.Context, PackageInput) (Candidate, error)
}

func (c *Coordinator) Catalog(ctx context.Context, id, search string) ([]CatalogEntry, error) {
	entries, err := c.sources.Entries(ctx, id)
	if err != nil {
		return nil, err
	}
	query := strings.ToLower(strings.TrimSpace(search))
	var matches []CatalogEntry
	for _, entry := range entries {
		if strings.Contains(strings.ToLower(entry.Name), query) || entry.Label.Mentions(query) {
			matches = append(matches, entry)
		}
	}
	return matches, nil
}
