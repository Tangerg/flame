package config

import (
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type Server struct {
	Listen         string
	LocalTokenPath string
	CORSOrigins    []string
	WorkspaceRoots []string
	WebDirectory   string
}

type Settings struct {
	ManagedSecrets   secret.Registry
	DefaultSelection flamemodel.Selection
	// A connection or utility model that a person chose takes the place of these.
	Connections  map[string]provider.Connection
	UtilityModel flamemodel.Selection

	ToolResultOffloadThreshold *int

	MCPExecutables       []string
	PluginCatalogs       map[string]string
	SandboxShell         bool
	SandboxReadOnlyPaths []string

	Server Server
}

const defaultToolResultOffloadThreshold = 50_000
