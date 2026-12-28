package workspace

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/fileobservation"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skillauthoring"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	hookdata "github.com/Tangerg/flame/sdk/go/hook"
	skillspec "github.com/Tangerg/scope/skills"
)

type AuthoredWatcher struct {
	hooksHome      string
	personalSkills *skillauthoring.Store
}

var _ workspaceapp.AuthoredResourceWatcher = AuthoredWatcher{}

func NewAuthoredWatcher(hooksHome string, personalSkills *skillauthoring.Store) (AuthoredWatcher, error) {
	if hooksHome == "" || !filepath.IsAbs(hooksHome) {
		return AuthoredWatcher{}, errors.New("workspace authored watcher: hooks home must be absolute")
	}
	if personalSkills == nil {
		return AuthoredWatcher{}, errors.New("workspace authored watcher: personal skill library is required")
	}
	return AuthoredWatcher{hooksHome: filepath.Clean(hooksHome), personalSkills: personalSkills}, nil
}

func (a AuthoredWatcher) Watch(
	scopes []workspaceapp.AuthoredScope,
	resources []workspaceapp.AuthoredResource,
	notify func(workspaceapp.AuthoredResource),
	fail func(error),
) (io.Closer, error) {
	targets := make([]fileobservation.Target, 0, 1+len(scopes)*2)
	if slices.Contains(resources, workspaceapp.AuthoredHooks) {
		targets = append(targets, fileobservation.Target{
			Key: string(workspaceapp.AuthoredHooks), Path: filepath.Join(a.hooksHome, hookdata.ConfigurationPath),
			MaxBytes: hookdata.MaxConfigurationFileBytes,
		})
		for _, scope := range scopes {
			directories, err := directoriesRootToLeaf(scope.RepositoryRoot, scope.Workspace)
			if err != nil {
				return nil, err
			}
			for _, directory := range directories {
				targets = append(targets, fileobservation.Target{
					Key: string(workspaceapp.AuthoredHooks), Path: filepath.Join(directory, hookdata.ConfigurationPath),
					MaxBytes: hookdata.MaxConfigurationFileBytes,
				})
			}
		}
	}
	hooks, err := fileobservation.Watch(targets, func([]string) { notify(workspaceapp.AuthoredHooks) }, fail)
	if err != nil {
		return nil, err
	}
	skills, err := fileobservation.WatchChildFiles(a.skillTargets(scopes, resources), func() { notify(workspaceapp.AuthoredSkills) }, func(err error) { fail(observationError(err)) })
	if err != nil {
		return nil, errors.Join(observationError(err), hooks.Close())
	}
	return authoredObservation{hooks: hooks, skills: skills}, nil
}

type authoredObservation struct {
	hooks  io.Closer
	skills io.Closer
}

func (a authoredObservation) Close() error {
	return errors.Join(a.hooks.Close(), a.skills.Close())
}

func (a AuthoredWatcher) skillTargets(
	scopes []workspaceapp.AuthoredScope,
	resources []workspaceapp.AuthoredResource,
) []fileobservation.ChildFileTarget {
	if !slices.Contains(resources, workspaceapp.AuthoredSkills) {
		return nil
	}
	personalRoot := a.personalSkills.Library()
	targets := make([]fileobservation.ChildFileTarget, 0, 2+len(scopes))
	targets = append(targets, skillFileTarget(personalRoot, personalRoot),
		skillFileTarget(a.personalSkills.ArchiveLibrary(), personalRoot))
	for _, scope := range scopes {
		targets = append(targets, skillFileTarget(skilldocument.RepositoryDirectory(scope.Workspace), scope.Workspace))
	}
	return targets
}

func skillFileTarget(path, boundary string) fileobservation.ChildFileTarget {
	return fileobservation.ChildFileTarget{
		Path: path, Boundary: boundary, FileName: skillspec.SkillFile,
		MaxEntries: domainskills.MaxSkillDirectoryEntries,
		MaxBytes:   domainskills.MaxAuthoredSkillDocumentBytes,
	}
}

func directoriesRootToLeaf(root, leaf string) ([]string, error) {
	root = filepath.Clean(root)
	leaf = filepath.Clean(leaf)
	relative, err := filepath.Rel(root, leaf)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return nil, fmt.Errorf("workspace authored watcher: workspace %q is outside repository root %q", leaf, root)
	}
	chain := []string{leaf}
	for current := leaf; current != root; {
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		chain = append(chain, parent)
		current = parent
	}
	slices.Reverse(chain)
	return chain, nil
}
