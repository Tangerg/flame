package main

import (
	"context"
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	"github.com/Tangerg/flame/sdk/go/skill"

	frame "github.com/Tangerg/frame/sdk/go"
)

func discoveryQuery() (frame.Implementation, error) {
	method, err := skillprovider.DiscoverMethod()
	if err != nil {
		return frame.Implementation{}, err
	}
	return method.ImplementQuery(func(_ context.Context, candidates skillprovider.Candidates) (skillprovider.Catalog, error) {
		return selectSources(candidates), nil
	})
}

// A later scope overrides an earlier one: repository over user over installation.
var sourcePrecedence = []skill.Scope{skill.Installation, skill.User, skill.Repository}

func sourceRank(scope skill.Scope) int { return slices.Index(sourcePrecedence, scope) + 1 }

func selectSources(input skillprovider.Candidates) skillprovider.Catalog {
	type preferred struct {
		rank   int
		source string
	}
	choices := make(map[string]preferred)
	for _, candidate := range input.Items {
		rank := sourceRank(candidate.Scope)
		old := choices[candidate.Name]
		switch {
		case rank > old.rank:
			choices[candidate.Name] = preferred{rank, candidate.Source}
		case rank == old.rank:
			choices[candidate.Name] = preferred{rank: rank}
		}
	}
	catalog := skillprovider.Catalog{Entries: []skillprovider.Choice{}}
	for _, name := range slices.Sorted(maps.Keys(choices)) {
		catalog.Entries = append(catalog.Entries, skillprovider.Choice{Name: name, Source: choices[name].source})
	}
	return catalog
}
