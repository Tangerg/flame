package workspace

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/fileobservation"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skillauthoring"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/hook"
	skillspec "github.com/Tangerg/scope/skills"
)

type AuthoredWatcher struct {
	hooksHome      string
	personalSkills *skillauthoring.Store
}

var _ workspace.AuthoredResourceWatcher = AuthoredWatcher{}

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
	scopes []workspace.AuthoredScope,
	resources []workspace.AuthoredResource,
	notify func(workspace.AuthoredResource),
	fail func(error),
) (io.Closer, error) {
	targets := make([]fileobservation.Target, 0, 1+len(scopes)*2)
	if slices.Contains(resources, workspace.AuthoredHooks) {
		targets = append(targets, fileobservation.Target{
			Key: string(workspace.AuthoredHooks), Path: filepath.Join(a.hooksHome, hook.ConfigurationPath),
			MaxBytes: hook.MaxConfigurationFileBytes,
		})
		for _, scope := range scopes {
			directories, err := directoriesRootToLeaf(scope.RepositoryRoot, scope.Workspace)
			if err != nil {
				return nil, err
			}
			for _, directory := range directories {
				targets = append(targets, fileobservation.Target{
					Key: string(workspace.AuthoredHooks), Path: filepath.Join(directory, hook.ConfigurationPath),
					MaxBytes: hook.MaxConfigurationFileBytes,
				})
			}
		}
	}
	hookWatch, err := fileobservation.Watch(targets, func([]string) { notify(workspace.AuthoredHooks) }, fail)
	if err != nil {
		return nil, err
	}
	skillWatch, err := fileobservation.WatchChildFiles(a.skillTargets(scopes, resources), func() { notify(workspace.AuthoredSkills) }, func(err error) { fail(observationError(err)) })
	if err != nil {
		return nil, errors.Join(observationError(err), hookWatch.Close())
	}
	return authoredObservation{hooks: hookWatch, skills: skillWatch}, nil
}

type authoredObservation struct {
	hooks  io.Closer
	skills io.Closer
}

func (a authoredObservation) Close() error {
	return errors.Join(a.hooks.Close(), a.skills.Close())
}

func (a AuthoredWatcher) skillTargets(
	scopes []workspace.AuthoredScope,
	resources []workspace.AuthoredResource,
) []fileobservation.ChildFileTarget {
	if !slices.Contains(resources, workspace.AuthoredSkills) {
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
		Path: path, Boundary: boundary, FileName: skillspec.FileName,
		MaxEntries: skills.MaxSkillDirectoryEntries,
		MaxBytes:   skills.MaxAuthoredSkillDocumentBytes,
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
