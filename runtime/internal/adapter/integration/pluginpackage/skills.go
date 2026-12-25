package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/promptsource"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/frame/sdk/go"
	skillspec "github.com/Tangerg/scope/skills"
	"github.com/samber/lo"
)

const skillsDirectory = "skills"

type skillInstallations interface {
	List(context.Context) ([]plugin.Snapshot, error)
	Get(context.Context, identity.InstallationID) (plugin.Snapshot, bool, error)
}
type Skills struct {
	releases      *Releases
	installations skillInstallations
}

func NewSkills(releases *Releases, installations skillInstallations) (*Skills, error) {
	if releases == nil {
		return nil, errors.New("pluginpackage: releases are required")
	}
	if lo.IsNil(installations) {
		return nil, errors.New("pluginpackage: skill installations are required")
	}
	return &Skills{releases: releases, installations: installations}, nil
}

func (s *Skills) SkillBundles(ctx context.Context) ([]promptsource.PackageSkillBundle, error) {
	installations, err := s.installations.List(ctx)
	if err != nil {
		return nil, err
	}
	var bundles []promptsource.PackageSkillBundle
	for _, snapshot := range installations {
		bundle, err := s.bundle(snapshot)
		if err != nil {
			return nil, err
		}
		if len(bundle.Skills) > 0 {
			bundles = append(bundles, bundle)
		}
	}
	return bundles, nil
}

func (s *Skills) KeptSkillBundles(ctx context.Context, dependencies []plugin.Dependency) ([]promptsource.PackageSkillBundle, error) {
	if err := plugin.ValidateDependencies(dependencies); err != nil {
		return nil, err
	}
	bundles := make([]promptsource.PackageSkillBundle, 0, len(dependencies))
	for _, dependency := range dependencies {
		snapshot, found, err := s.installations.Get(ctx, dependency.InstallationID)
		if err != nil {
			return nil, err
		}
		if !found || snapshot.Installation.Dependency() != dependency {
			return nil, errors.Join(workspaceapp.ErrSkillUnavailable, plugin.ErrStale)
		}
		bundle, err := s.bundle(snapshot)
		if err != nil {
			return nil, err
		}
		if len(bundle.Skills) == 0 {
			return nil, workspaceapp.ErrSkillUnavailable
		}
		bundles = append(bundles, bundle)
	}
	return bundles, nil
}

// bundle is empty while the installation offers no Skill.
func (s *Skills) bundle(snapshot plugin.Snapshot) (promptsource.PackageSkillBundle, error) {
	installation, release := snapshot.Installation, snapshot.Selected
	if !installation.Enabled() {
		return promptsource.PackageSkillBundle{}, nil
	}
	enabled, err := installation.EnabledSkills(release)
	if err != nil {
		return promptsource.PackageSkillBundle{}, err
	}
	root, err := s.releases.Root(release.Digest())
	if err != nil {
		return promptsource.PackageSkillBundle{}, err
	}
	return promptsource.PackageSkillBundle{Root: filepath.Join(root, skillsDirectory), Skills: enabled, Dependency: installation.Dependency()}, nil
}

func (s *Skills) ReadSkillResource(ctx context.Context, dependency plugin.Dependency, name, resource string) ([]byte, error) {
	if err := skillspec.ValidateName(name); err != nil {
		return nil, fmt.Errorf("%w: Skill name: %w", plugin.ErrInvalid, err)
	}
	if !fs.ValidPath(resource) || strings.ContainsRune(resource, '\\') {
		return nil, fmt.Errorf("%w: Skill resource identity", plugin.ErrInvalid)
	}
	snapshot, found, err := s.installations.Get(ctx, dependency.InstallationID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.Join(workspaceapp.ErrSkillUnavailable, plugin.ErrNotFound)
	}
	installation, release := snapshot.Installation, snapshot.Selected
	if installation.Dependency() != dependency {
		return nil, errors.Join(workspaceapp.ErrSkillUnavailable, plugin.ErrStale)
	}
	enabled, err := installation.EnabledSkills(release)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(enabled, func(skill plugin.Skill) bool { return skill.Name == name }) {
		return nil, workspaceapp.ErrSkillUnavailable
	}
	limit := int64(domainskills.MaxSkillResourceBytes)
	if resource == skillspec.SkillFile {
		limit = domainskills.MaxAuthoredSkillDocumentBytes
	}
	content, err := s.releases.readResource(ctx, installation, "skills/"+name+"/"+resource, limit)
	if cause := frame.ContextError(ctx); cause != nil {
		return nil, errors.Join(cause, err)
	}
	if errors.Is(err, errResourceLimit) {
		if resource == skillspec.SkillFile {
			return nil, errors.Join(domainskills.ErrDocumentTooLarge, err)
		}
		return nil, errors.Join(domainskills.ErrResourceTooLarge, err)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", workspaceapp.ErrSkillUnavailable, err)
	}
	return content, nil
}
