package config

import (
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type Server struct {
	Listen         string
	NoLocalToken   bool
	LocalTokenPath string
	CORSOrigins    []string
	WebDirectory   string
}

type Settings struct {
	DefaultSelection      flamemodel.Selection
	ProviderSeeds         []provider.Provider
	EnvironmentCredential provider.EnvironmentCredential
	UtilityRole           modelref.Role

	ToolResultOffloadThreshold *int

	SandboxShell         bool
	SandboxReadOnlyPaths []string

	Server Server
}

const defaultToolResultOffloadThreshold = 50_000
