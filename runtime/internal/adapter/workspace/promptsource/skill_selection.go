package promptsource

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
	skillspec "github.com/Tangerg/scope/skills"
)

var errPackageSkillConflict = errors.New("promptsource: package Skill name conflict")

type skillDocumentSource interface {
	skillspec.ResourceSource
	document(context.Context, string) (*skillspec.Skill, []byte, error)
	documentPath(string) string
}

type selectedSkill struct {
	source      skillDocumentSource
	origin      workspaceapp.SkillSource
	packageCopy bool
}

type resolvedSkills struct {
	choices []skilllearning.Choice
	byName  map[string]selectedSkill
}

func resolveSkills(ctx context.Context, workspaceRoot, userDir string, sources SkillSources, kept *SkillSelection) (*resolvedSkills, error) {
	repository, err := openRuntimeSkillSource(RepositorySkillDir(workspaceRoot), workspaceRoot)
	if err != nil {
		return nil, err
	}
	user, err := openRuntimeSkillSource(userDir, userDir)
	if err != nil {
		return nil, err
	}
	var bundles []PackageSkillBundle
	if kept == nil {
		bundles, err = sources.Packages.SkillBundles(ctx)
	} else {
		bundles, err = sources.Packages.KeptSkillBundles(ctx, kept.Packages)
	}
	if err != nil {
		return nil, err
	}
	set := candidates{readers: make(map[skilllearning.Choice]selectedSkill), copies: make(map[string]int)}
	if err := set.bundles(bundles, sources.Packages); err != nil {
		return nil, err
	}
	if err := set.directories(ctx, user, repository); err != nil {
		return nil, err
	}
	var choices []skilllearning.Choice
	if kept != nil {
		choices = kept.Choices
	} else if choices, err = set.choose(ctx, sources.Discover); err != nil {
		return nil, err
	}
	return &resolvedSkills{choices: choices, byName: set.read(choices)}, nil
}

func (s *resolvedSkills) names() []string {
	return slices.Sorted(maps.Keys(s.byName))
}

func (s *resolvedSkills) find(ctx context.Context, name string) (selectedSkill, error) {
	if err := skillSourceContextError(ctx, skillSourceSelect); err != nil {
		return selectedSkill{}, err
	}
	selected, found := s.byName[name]
	if !found {
		return selectedSkill{}, skillspec.ErrSkillNotFound
	}
	if selected.source == nil {
		return selectedSkill{}, errors.Join(workspaceapp.ErrSkillUnavailable, errPackageSkillConflict)
	}
	return selected, nil
}

func (s *resolvedSkills) selection() SkillSelection {
	var packages []plugin.Dependency
	for _, selected := range s.byName {
		if dependency, installed := selected.origin.Installation(); installed && selected.source != nil {
			packages = append(packages, dependency)
		}
	}
	return SkillSelection{Choices: s.choices, Packages: plugin.CompactDependencies(packages)}
}

func (s *runtimeSkillOverlay) modelSource(ctx context.Context, name string) (skillspec.ResourceSource, error) {
	selected, err := s.selected.find(ctx, name)
	if err != nil {
		return nil, err
	}
	if selected.origin.Scope() == domainskills.ScopeUser {
		return s.decorateUser(selected.source), nil
	}
	return selected.source, nil
}
