package workspace

import (
	"fmt"
	"io"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/samber/lo"
)

type AuthoredResource string

const (
	AuthoredHooks  AuthoredResource = AuthoredResource(invalidation.Hooks)
	AuthoredSkills AuthoredResource = AuthoredResource(invalidation.Skills)
)

func (a AuthoredResource) Valid() bool {
	return a == AuthoredHooks || a == AuthoredSkills
}

func (a AuthoredResource) InvalidationResource() invalidation.Resource {
	if !a.Valid() {
		return ""
	}
	return invalidation.Resource(a)
}

type AuthoredScope struct {
	Workspace      string
	RepositoryRoot string
}

type AuthoredResourceWatcher interface {
	Watch(
		scopes []AuthoredScope,
		resources []AuthoredResource,
		notify func(AuthoredResource),
		report func(error),
	) (io.Closer, error)
}

type AuthoredWatch struct {
	scope       *Scope
	directories directoryInspector
	watcher     AuthoredResourceWatcher
}

func NewAuthoredWatch(scope *Scope, directories directoryInspector, watcher AuthoredResourceWatcher) (*AuthoredWatch, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{name: "scope", value: scope},
		{name: "workspace inspector", value: directories},
		{name: "resource watcher", value: watcher},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("workspace: authored watch %s is required", required.name)
		}
	}
	return &AuthoredWatch{scope: scope, directories: directories, watcher: watcher}, nil
}

func (a *AuthoredWatch) Watch(
	cwds []string,
	resources []AuthoredResource,
	notify func(AuthoredResource),
	report func(error),
) (io.Closer, error) {
	resources, err := distinctAuthoredResources(resources)
	if err != nil {
		return nil, err
	}
	if len(resources) == 0 {
		return nil, nil
	}
	seen := make(map[AuthoredScope]struct{}, len(cwds))
	scopes := make([]AuthoredScope, 0, len(cwds))
	for _, cwd := range cwds {
		root, err := a.scope.ResolveRoot(cwd)
		if err != nil {
			return nil, err
		}
		inspection, err := a.directories.Inspect(root)
		if err != nil {
			return nil, err
		}
		if inspection.Missing || inspection.RepositoryRoot == "" {
			return nil, ErrCWDUnavailable
		}
		scope := AuthoredScope{Workspace: root, RepositoryRoot: inspection.RepositoryRoot}
		if _, duplicate := seen[scope]; duplicate {
			continue
		}
		seen[scope] = struct{}{}
		scopes = append(scopes, scope)
	}
	return a.watcher.Watch(scopes, resources, notify, report)
}

func distinctAuthoredResources(resources []AuthoredResource) ([]AuthoredResource, error) {
	out := make([]AuthoredResource, 0, len(resources))
	for _, resource := range resources {
		if !resource.Valid() {
			return nil, fmt.Errorf("workspace: authored resource %q is not observable", resource)
		}
		if !slices.Contains(out, resource) {
			out = append(out, resource)
		}
	}
	return out, nil
}
