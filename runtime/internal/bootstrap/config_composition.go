package bootstrap

import (
	"path/filepath"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
)

func composeConfig(cfg config.Settings, stores *persistence.Bundle, providers models.ProviderRegistry, buildID string, deployment localruntime.Distribution, preset distributionPreset) assemblyConfig {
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
		providerRegistry:           providers,
		defaultSelection:           cfg.DefaultSelection,
		checkpointDir:              filepath.Join(stores.DataDirectory, "checkpoints"),
		toolResultOffloadThreshold: cfg.ToolResultOffloadThreshold,
		approvalMode:               approval.ModeBalanced,
	}
}
