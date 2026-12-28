package skillcatalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/skill"
	"github.com/samber/lo"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
)

type Discover func(context.Context, skillprovider.Candidates) (skillprovider.Catalog, error)

type Sources struct {
	Packages Packages
	Discover Discover
}

func (s Sources) Validate() error {
	if lo.IsNil(s.Packages) || s.Discover == nil {
		return errors.New("skillcatalog: packages and discovery are required")
	}
	return nil
}

func (s *resolvedSkills) discover(ctx context.Context, discover Discover) error {
	var items []skillprovider.Candidate
	offered := make(map[skillprovider.Choice]workspaceapp.SkillSource)
	s.installedCopies = make(map[string]int)
	for origin, reader := range s.readers {
		names, err := reader.names(ctx)
		if err != nil {
			return err
		}
		source := origin.Reference()
		for _, name := range names {
			offered[skillprovider.Choice{Name: name, Source: source}] = origin
			items = append(items, skillprovider.Candidate{Name: name, Source: source, Scope: origin.Scope()})
			if origin.Scope() == skill.Installation {
				s.installedCopies[name]++
			}
		}
	}
	if len(items) == 0 {
		return nil
	}
	slices.SortFunc(items, func(a, b skillprovider.Candidate) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Source, b.Source))
	})
	catalog, err := discover(ctx, skillprovider.Candidates{Items: items})
	if err != nil {
		return err
	}
	s.choices = make(Selection, len(catalog.Entries))
	for _, choice := range catalog.Entries {
		origin, found := offered[choice]
		conflict := choice.Source == "" && s.installedCopies[choice.Name] > 1
		_, chosen := s.choices[choice.Name]
		if chosen || !found && !conflict {
			return fmt.Errorf("%w: the Skills provider chose %q from a source it was not offered", workspaceapp.ErrSkillUnavailable, choice.Name)
		}
		s.choices[choice.Name] = origin
	}
	return nil
}
