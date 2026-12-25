package promptsource

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	"github.com/Tangerg/flame/sdk/go/skill"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
	skillspec "github.com/Tangerg/scope/skills"
)

var errPackageSkillConflict = errors.New("promptsource: package Skill name conflict")

// SkillSelection is what a Run chose to read when it started. The Run keeps
// it, so no later provider, release or directory replaces a choice.
type SkillSelection []skillprovider.Choice

func (s SkillSelection) Validate() error {
	names := make(map[string]bool, len(s))
	for _, choice := range s {
		if choice.Name == "" || names[choice.Name] {
			return errors.New("promptsource: a Skill selection requires distinct names")
		}
		names[choice.Name] = true
	}
	_, err := s.Packages()
	return err
}

// Packages are the plugin releases that supply the chosen Skills.
func (s SkillSelection) Packages() ([]plugin.Dependency, error) {
	var releases []plugin.Dependency
	for _, choice := range s {
		switch choice.Source {
		case "", string(skill.User), string(skill.Repository):
			continue
		}
		release, err := plugin.ParseDependency(choice.Source)
		if err != nil {
			return nil, err
		}
		releases = append(releases, release)
	}
	return plugin.CompactDependencies(releases), nil
}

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
	choices SkillSelection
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
	bundles, err := sources.bundles(ctx, kept)
	if err != nil {
		return nil, err
	}
	set := candidates{readers: make(map[skillprovider.Choice]selectedSkill), copies: make(map[string]int)}
	if err := set.bundles(bundles, sources.Packages); err != nil {
		return nil, err
	}
	if err := set.directories(ctx, user, repository); err != nil {
		return nil, err
	}
	if kept != nil {
		return &resolvedSkills{choices: *kept, byName: set.read(*kept)}, nil
	}
	choices, err := set.choose(ctx, sources.Discover)
	if err != nil {
		return nil, err
	}
	return &resolvedSkills{choices: choices, byName: set.read(choices)}, nil
}

func (s SkillSources) bundles(ctx context.Context, kept *SkillSelection) ([]PackageSkillBundle, error) {
	if kept == nil {
		return s.Packages.SkillBundles(ctx)
	}
	releases, err := kept.Packages()
	if err != nil {
		return nil, err
	}
	return s.Packages.KeptSkillBundles(ctx, releases)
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
