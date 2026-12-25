package bootstrap

import (
	"io"
	"path/filepath"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
)

func composeConfig(cfg config.Settings, stores *persistence.Bundle, buildID string, deployment localruntime.Distribution, preset distributionPreset) assemblyConfig {
	return assemblyConfig{
		managedSecrets:             cfg.ManagedSecrets,
		stores:                     stores,
		deployment:                 deployment,
		distribution:               preset,
		resources:                  []io.Closer{stores},
		buildID:                    buildID,
		skillsUserDir:              filepath.Join(stores.DataDirectory, "skills"),
		pluginCatalogs:             cfg.PluginCatalogs,
		mcpExecutables:             cfg.MCPExecutables,
		sandboxShell:               cfg.SandboxShell,
		sandboxReadOnlyPaths:       cfg.SandboxReadOnlyPaths,
		sandboxDir:                 filepath.Join(stores.DataDirectory, "sandbox"),
		defaultSelection:           cfg.DefaultSelection,
		connections:                cfg.Connections,
		utilityModel:               cfg.UtilityModel,
		checkpointDir:              filepath.Join(stores.DataDirectory, "checkpoints"),
		toolResultOffloadThreshold: cfg.ToolResultOffloadThreshold,
		approvalMode:               approval.ModeBalanced,
	}
}
