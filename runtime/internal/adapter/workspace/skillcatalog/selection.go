package skillcatalog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/skill"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	skillspec "github.com/Tangerg/scope/skills"
)

var errPackageSkillConflict = errors.New("skillcatalog: package Skill name conflict")

// Selection records the chosen source for each name. An empty source
// records a conflict between installed copies.
type Selection map[string]workspaceapp.SkillSource

func (s Selection) Validate() error {
	for name := range s {
		if err := skillspec.ValidateName(name); err != nil {
			return err
		}
	}
	return nil
}

func (s Selection) uses(scope skill.Scope) bool {
	for _, source := range s {
		if source.Scope() == scope {
			return true
		}
	}
	return false
}

func (s Selection) Packages() []plugin.Dependency {
	var releases []plugin.Dependency
	for _, source := range s {
		if release, ok := source.Installation(); ok {
			releases = append(releases, release)
		}
	}
	return plugin.CompactDependencies(releases)
}

type skillDocumentSource interface {
	names(context.Context) ([]string, error)
	Lookup(context.Context, string) (skillspec.Summary, error)
	OpenResource(context.Context, string, string) (fs.File, error)
	document(context.Context, string) (*skillspec.Skill, []byte, error)
	documentPath(string) string
}

type resolvedSkills struct {
	choices         Selection
	readers         map[workspaceapp.SkillSource]skillDocumentSource
	installedCopies map[string]int
}

func resolveSkills(ctx context.Context, workspaceRoot session.Workspace, userDir string, sources Sources, kept *Selection) (*resolvedSkills, error) {
	s := &resolvedSkills{readers: make(map[workspaceapp.SkillSource]skillDocumentSource)}
	if kept == nil || kept.uses(skill.Repository) {
		if err := directoryid.Verify(workspaceRoot); err != nil {
			return nil, fmt.Errorf("%w: %w", workspaceapp.ErrCWDUnavailable, err)
		}
		if err := s.library(skill.Repository, skilldocument.RepositoryDirectory(workspaceRoot.Path()), workspaceRoot.Path()); err != nil {
			return nil, err
		}
	}
	if kept == nil || kept.uses(skill.User) {
		if err := s.library(skill.User, userDir, userDir); err != nil {
			return nil, err
		}
	}
	bundles, err := sources.bundles(ctx, kept)
	if err != nil {
		return nil, err
	}
	for _, bundle := range bundles {
		origin := workspaceapp.InstallationSkillSource(bundle.Dependency)
		s.readers[origin] = &packageSkillSource{bundle: bundle, authority: sources.Packages}
	}
	// A waiting Run must not discover new names or depend on unselected libraries.
	if kept != nil {
		s.choices = *kept
		return s, nil
	}
	if err := s.discover(ctx, sources.Discover); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *resolvedSkills) library(scope skill.Scope, path, boundary string) error {
	directory, err := openRuntimeSkillSource(path, boundary)
	if err != nil || directory == nil {
		return err
	}
	source, err := workspaceapp.DirectorySkillSource(scope, directory.root.ID())
	if err != nil {
		return err
	}
	s.readers[source] = directory
	return nil
}

func (s Sources) bundles(ctx context.Context, kept *Selection) ([]Bundle, error) {
	if kept == nil {
		return s.Packages.Bundles(ctx)
	}
	return s.Packages.KeptBundles(ctx, kept.Packages())
}

func (s *resolvedSkills) lookupID(id string) (string, bool) {
	for name, origin := range s.choices {
		if !origin.Empty() && origin.ID(name) == id {
			return name, true
		}
	}
	return "", false
}

func (s *resolvedSkills) names() []string { return slices.Sorted(maps.Keys(s.choices)) }

func (s *resolvedSkills) find(ctx context.Context, name string) (skillDocumentSource, error) {
	if err := skillSourceContextError(ctx, skillSourceSelect); err != nil {
		return nil, err
	}
	source, chosen := s.choices[name]
	if chosen && source.Empty() {
		return nil, errors.Join(workspaceapp.ErrSkillUnavailable, errPackageSkillConflict)
	}
	reader, available := s.readers[source]
	if !available {
		return nil, skillspec.ErrSkillNotFound
	}
	return reader, nil
}
