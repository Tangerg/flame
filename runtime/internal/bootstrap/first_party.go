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

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	"github.com/Tangerg/frame"
	framehost "github.com/Tangerg/frame/host"
)

const distributionProvidersFile = "providers.json"

func initializeFirstPartyPlugins(ctx context.Context, stores *persistence.Bundle, host framehost.Host, packages *pluginpackage.Releases, directory string) error {
	return plugins.Initialize(ctx, host, stores.Installations, packages, func() (plugins.Distribution, error) {
		return readDistribution(ctx, directory)
	}, stores.ProviderSelections)
}

func readDistribution(ctx context.Context, directory string) (_ plugins.Distribution, err error) {
	if err := frame.ContextError(ctx); err != nil {
		return plugins.Distribution{}, err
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
	var distribution plugins.Distribution
	var foundProviders bool
	for _, entry := range entries {
		switch {
		case entry.Name() == distributionProvidersFile && entry.Type().IsRegular():
			foundProviders = true
		case entry.IsDir():
			distribution.Sources = append(distribution.Sources, filepath.Join(directory, entry.Name()))
		default:
			return plugins.Distribution{}, fmt.Errorf("runtime: plugin distribution contains unexpected entry %q", entry.Name())
		}
	}
	if !foundProviders {
		return plugins.Distribution{}, errors.New("runtime: plugin distribution requires providers.json")
	}
	preset, err := os.ReadFile(filepath.Join(directory, distributionProvidersFile))
	if err != nil {
		return plugins.Distribution{}, fmt.Errorf("runtime: read distribution providers: %w", err)
	}
	if err := json.Unmarshal(preset, &distribution.Providers, json.RejectUnknownMembers(true)); err != nil {
		return plugins.Distribution{}, fmt.Errorf("runtime: decode distribution providers: %w", err)
	}
	if distribution.Providers == nil {
		return plugins.Distribution{}, errors.New("runtime: distribution providers must be an array")
	}
	slices.Sort(distribution.Sources)
	return distribution, nil
}
