package promptsource

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/skill"
	"github.com/samber/lo"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
)

// SkillSelection is what a Run chose to read when it started. The Run keeps
// it, so no later provider, release or directory replaces a choice.
type SkillSelection struct {
	Choices  []skillprovider.Choice
	Packages []plugin.Dependency
}

type DiscoverSkills func(context.Context, skillprovider.Candidates) (skillprovider.Catalog, error)

type SkillSources struct {
	Packages PackageSkills
	Discover DiscoverSkills
}

func (s SkillSources) Validate() error {
	if lo.IsNil(s.Packages) || s.Discover == nil {
		return errors.New("skill sources: package skills and discovery are required")
	}
	return nil
}

type candidates struct {
	readers map[skillprovider.Choice]selectedSkill
	items   []skillprovider.Candidate
	// copies counts the installed packages that supply each name.
	copies map[string]int
}

func (c *candidates) add(name, source string, scope skill.Scope, reader selectedSkill) error {
	ref := skillprovider.Choice{Name: name, Source: source}
	if _, exists := c.readers[ref]; exists {
		return errors.New("skill discovery: duplicate admitted source")
	}
	c.readers[ref] = reader
	c.items = append(c.items, skillprovider.Candidate{Name: name, Source: source, Scope: scope})
	if scope == skill.Installation {
		c.copies[name]++
	}
	return nil
}

func (c *candidates) directories(ctx context.Context, user, repository *SkillSource) error {
	for _, layer := range []struct {
		source *SkillSource
		origin workspaceapp.SkillSource
		scope  skill.Scope
	}{
		{user, workspaceapp.UserSkillSource(), skill.User}, {repository, workspaceapp.RepositorySkillSource(), skill.Repository},
	} {
		if layer.source == nil {
			continue
		}
		entries, err := layer.source.directoryEntries(ctx)
		if err != nil {
			return err
		}
		for _, name := range skillCandidateNames(entries) {
			if err := c.add(name, string(layer.scope), layer.scope, selectedSkill{source: layer.source, origin: layer.origin}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *candidates) bundles(bundles []PackageSkillBundle, packages PackageSkills) error {
	for _, bundle := range bundles {
		origin, err := workspaceapp.InstallationSkillSource(bundle.Dependency)
		if err != nil {
			return err
		}
		source := &packageSkillSource{bundle: bundle, authority: packages}
		id := bundle.Dependency.InstallationID.String() + "/" + bundle.Dependency.Digest.String()
		for _, bundled := range bundle.Skills {
			if err := c.add(bundled.Name, id, skill.Installation, selectedSkill{source: source, origin: origin}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *candidates) choose(ctx context.Context, discover DiscoverSkills) ([]skillprovider.Choice, error) {
	if len(c.items) == 0 {
		return nil, nil
	}
	slices.SortFunc(c.items, func(a, b skillprovider.Candidate) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Source, b.Source))
	})
	catalog, err := discover(ctx, skillprovider.Candidates{Items: c.items})
	if err != nil {
		return nil, err
	}
	chosen := make(map[string]bool, len(catalog.Entries))
	for _, choice := range catalog.Entries {
		_, offered := c.readers[choice]
		conflict := choice.Source == "" && c.copies[choice.Name] > 1
		if chosen[choice.Name] || !offered && !conflict {
			return nil, fmt.Errorf("%w: the Skills provider chose %q from a source it was not offered", workspaceapp.ErrSkillUnavailable, choice.Name)
		}
		chosen[choice.Name] = true
	}
	return catalog.Entries, nil
}

// read leaves out a chosen Skill whose directory is gone, so that a waiting
// Run resumes and is told that the Skill no longer exists.
func (c *candidates) read(choices []skillprovider.Choice) map[string]selectedSkill {
	byName := make(map[string]selectedSkill, len(choices))
	for _, choice := range choices {
		reader, found := c.readers[choice]
		if !found && choice.Source != "" {
			continue
		}
		reader.packageCopy = c.copies[choice.Name] > 0
		byName[choice.Name] = reader
	}
	return byName
}
