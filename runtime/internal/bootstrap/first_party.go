package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
)

const distributionPresetFile = "preset.json"

type workspaceToolProfile string

const (
	workspaceToolsReadOnly workspaceToolProfile = "read-only"
	workspaceToolsCoding   workspaceToolProfile = "coding"
)

type distributionPreset struct {
	Packages       map[string]*bool          `json:"packages"`
	Providers      []plugins.DefaultProvider `json:"providers"`
	Instructions   string                    `json:"instructions"`
	WorkspaceTools workspaceToolProfile      `json:"workspaceTools"`
	Shell          string                    `json:"shell"`
	WorkspaceGit   *workspaceGitPreset       `json:"workspaceGit"`
}

type workspaceGitPreset struct {
	Executable string `json:"executable"`
	Writer     string `json:"writer"`
}

func readDistributionPreset(directory string) (distributionPreset, error) {
	data, err := os.ReadFile(filepath.Join(directory, distributionPresetFile))
	if errors.Is(err, os.ErrNotExist) {
		return distributionPreset{WorkspaceTools: workspaceToolsReadOnly}, nil
	}
	if err != nil {
		return distributionPreset{}, fmt.Errorf("runtime: read distribution preset: %w", err)
	}
	var preset distributionPreset
	if err := json.Unmarshal(data, &preset, json.RejectUnknownMembers(true)); err != nil {
		return distributionPreset{}, fmt.Errorf("runtime: decode distribution preset: %w", err)
	}
	if preset.Packages == nil {
		return distributionPreset{}, errors.New("runtime: distribution packages must be an object")
	}
	if preset.Providers == nil {
		return distributionPreset{}, errors.New("runtime: distribution providers must be an array")
	}
	if preset.Shell != "" && !filepath.IsAbs(preset.Shell) {
		return distributionPreset{}, errors.New("runtime: distribution shell must be an absolute executable path")
	}
	if git := preset.WorkspaceGit; git != nil {
		if git.Executable == "" || (!filepath.IsAbs(git.Executable) && filepath.Base(git.Executable) != git.Executable) {
			return distributionPreset{}, errors.New("runtime: distribution Git requires an executable name or absolute path")
		}
		if !filepath.IsLocal(git.Writer) || filepath.Base(git.Writer) != git.Writer {
			return distributionPreset{}, errors.New("runtime: distribution Git writer requires a companion filename")
		}
	}
	switch preset.WorkspaceTools {
	case workspaceToolsReadOnly, workspaceToolsCoding:
		return preset, nil
	default:
		return distributionPreset{}, fmt.Errorf("runtime: distribution workspaceTools must be %q or %q", workspaceToolsReadOnly, workspaceToolsCoding)
	}
}

func readDistribution(ctx context.Context, directory string, preset distributionPreset) (_ plugins.Distribution, err error) {
	if err := frame.ContextError(ctx); err != nil {
		return plugins.Distribution{}, err
	}
	if preset.Packages == nil {
		return plugins.Distribution{}, nil
	}
	root, err := os.Open(directory)
	if err != nil {
		return plugins.Distribution{}, fmt.Errorf("runtime: open plugin distribution: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	entries, readErr := root.ReadDir(plugin.MaxInstallations + 2)
	if errors.Is(readErr, io.EOF) {
		readErr = nil
	}
	if err := errors.Join(readErr, frame.ContextError(ctx)); err != nil {
		return plugins.Distribution{}, fmt.Errorf("runtime: read plugin distribution: %w", err)
	}
	distribution := plugins.Distribution{Packages: make([]plugins.DistributionPackage, 0, len(preset.Packages)), Providers: preset.Providers}
	for _, entry := range entries {
		switch {
		case entry.Name() == distributionPresetFile:
			continue
		case entry.IsDir():
			enabled, declared := preset.Packages[entry.Name()]
			if !declared {
				return plugins.Distribution{}, fmt.Errorf("runtime: plugin distribution contains unlisted package %q", entry.Name())
			}
			if enabled == nil {
				return plugins.Distribution{}, fmt.Errorf("runtime: initial enablement of distribution package %q must be a boolean", entry.Name())
			}
			item, err := pluginpackage.ReadDistributionPackage(ctx, filepath.Join(directory, entry.Name()), *enabled)
			if err != nil {
				return plugins.Distribution{}, fmt.Errorf("runtime: read distribution manifest %q: %w", entry.Name(), err)
			}
			if _, duplicate := distribution.Find(item.Entry.Name); duplicate {
				return plugins.Distribution{}, fmt.Errorf("runtime: duplicate distribution package %q", item.Entry.Name)
			}
			distribution.Packages = append(distribution.Packages, item)
		default:
			return plugins.Distribution{}, fmt.Errorf("runtime: plugin distribution contains unexpected entry %q", entry.Name())
		}
	}
	if len(distribution.Packages) != len(preset.Packages) {
		return plugins.Distribution{}, errors.New("runtime: declared distribution package directories are missing")
	}
	slices.SortFunc(distribution.Packages, func(a, b plugins.DistributionPackage) int {
		return strings.Compare(a.Directory, b.Directory)
	})
	return distribution, nil
}
