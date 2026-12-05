package bootstrap

import (
	"path/filepath"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
)

func composeConfig(cfg config.Settings, stores *persistence.Bundle, buildID string, deployment localruntime.Distribution, preset distributionPreset) (assemblyConfig, error) {
	var environment provider.Provider
	if raw, set := cfg.APIKey.EnvironmentValue(); set {
		entry, err := provider.New(cfg.DefaultSelection.Provider())
		if err != nil {
			return assemblyConfig{}, err
		}
		key, err := provider.NewAPIKey(raw)
		if err != nil {
			return assemblyConfig{}, err
		}
		environment = entry.WithEnvironmentFallback(key)
	}
	return assemblyConfig{
		stores:                     stores,
		deployment:                 deployment,
		distribution:               preset,
		resources:                  []terminalResource{stores},
		buildID:                    buildID,
		skillsUserDir:              filepath.Join(stores.DataDirectory, "skills"),
		sandboxShell:               cfg.SandboxShell,
		sandboxReadOnlyPaths:       cfg.SandboxReadOnlyPaths,
		sandboxDir:                 filepath.Join(stores.DataDirectory, "sandbox"),
		environmentProvider:        environment,
		defaultSelection:           cfg.DefaultSelection,
		checkpointDir:              filepath.Join(stores.DataDirectory, "checkpoints"),
		toolResultOffloadThreshold: cfg.ToolResultOffloadThreshold,
		approvalMode:               approval.ModeBalanced,
	}, nil
}
