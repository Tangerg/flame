package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/environment"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
	"github.com/Tangerg/frame/runtime/managed"
	"github.com/samber/lo"
)

type modelProviderAdapters interface {
	modeladapter.ProviderCapabilities
	OpenChat(context.Context, flamemodel.Selection, provider.Provider) (modeladapter.ResolvedChat, error)
	RestoreChat(context.Context, flamemodel.Selection, *modeladapter.ProviderCapture) (modeladapter.ResolvedChat, error)
	OpenEmbedding(context.Context, flamemodel.Selection, provider.Provider) (modeladapter.ResolvedEmbedding, error)
}

type assemblyConfig struct {
	managedSecrets     secret.Registry
	stores             *persistence.Bundle
	processRunner      *managed.Supervisor
	closeProcessRunner func(context.Context) error
	deployment         localruntime.Distribution

	distribution           distributionPreset
	initializeDistribution bool

	releaseCatalog    releasecatalog.Client
	releaseCheckEvery time.Duration

	buildID string

	modelProviders modelProviderAdapters

	skillsUserDir string

	resources []io.Closer

	mcpExecutables       []string
	pluginCatalogs       map[string]string
	sandboxShell         bool
	sandboxReadOnlyPaths []string

	sandboxDir string

	approvalMode approval.Mode

	defaultSelection flamemodel.Selection
	connections      map[string]provider.Connection
	utilityModel     flamemodel.Selection

	checkpointDir string

	// environment is what this process was started with.
	environment []string
	userHome    string

	defaultWorkspacePath string

	toolResultOffloadThreshold *int
}

// userEnvironment is what the user's own commands see. The configured home is
// theirs, also where this process was started with another one.
func (c assemblyConfig) userEnvironment() []string {
	return environment.With(environment.WithoutFlame(c.environment), "HOME="+c.userHome)
}

// accountEnvironment is what the programs of plugins and MCP servers see.
func (c assemblyConfig) accountEnvironment() []string {
	return environment.Account(c.userEnvironment())
}

func validateAssemblyConfig(c assemblyConfig) error {
	if c.stores == nil {
		return errors.New("runtime: Stores is required")
	}
	if c.processRunner == nil {
		return errors.New("runtime: process runner is required")
	}
	if err := c.validatePaths(); err != nil {
		return err
	}
	if c.modelProviders != nil && lo.IsNil(c.modelProviders) {
		return errors.New("runtime: model providers are typed nil")
	}
	if _, err := runs.ParseBuild(c.buildID); err != nil {
		return fmt.Errorf("runtime: BuildID: %w", err)
	}
	if err := c.defaultSelection.ValidateExact(); err != nil {
		return fmt.Errorf("runtime: default model selection: %w", err)
	}
	return nil
}

func (c assemblyConfig) validatePaths() error {
	type configuredPath struct{ name, value string }
	for _, required := range []configuredPath{
		{name: "UserHome", value: c.userHome},
		{name: "DefaultWorkspacePath", value: c.defaultWorkspacePath},
		{name: "SkillsUserDir", value: c.skillsUserDir},
	} {
		if required.value == "" {
			return fmt.Errorf("runtime: %s is required", required.name)
		}
		if !filepath.IsAbs(required.value) {
			return fmt.Errorf("runtime: %s must be absolute", required.name)
		}
	}
	for _, optional := range []configuredPath{
		{name: "SandboxDir", value: c.sandboxDir},
		{name: "CheckpointDir", value: c.checkpointDir},
	} {
		if optional.value != "" && !filepath.IsAbs(optional.value) {
			return fmt.Errorf("runtime: %s must be absolute when set", optional.name)
		}
	}
	for index, configuredPath := range c.sandboxReadOnlyPaths {
		if configuredPath != "" && !filepath.IsAbs(configuredPath) {
			return fmt.Errorf("runtime: SandboxReadOnlyPaths[%d] must be absolute when set", index)
		}
	}
	return nil
}
