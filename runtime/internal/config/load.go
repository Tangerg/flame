package config

import (
	"bytes"
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"

	"github.com/spf13/viper"
)

const (
	configFile                      = "config.yaml"
	maximumRuntimeConfigBytes int64 = 256 << 10
)

func Load(ctx context.Context, configDirectories []string, trustedDirectory string) (Settings, error) {
	v := viper.New()
	v.SetConfigType("yaml")

	v.SetDefault("server.listen", localruntime.DefaultListenAddress)
	v.SetDefault("toolResultOffload.enabled", true)
	v.SetDefault("toolResultOffload.threshold", defaultToolResultOffloadThreshold)

	v.SetEnvPrefix("FLAME")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	for _, key := range []string{
		"server.listen", "server.localTokenPath", "server.corsOrigins", "server.webDirectory", "server.workspaceRoots",
		"sandbox.shell", "sandbox.readOnlyPaths", "toolResultOffload.enabled", "toolResultOffload.threshold",
	} {
		v.MustBindEnv(key)
	}

	configPath, content, err := readConfigFile(ctx, configDirectories)
	if err != nil {
		return Settings{}, err
	}
	if configPath != "" {
		v.SetConfigFile(configPath)
		if err := v.ReadConfig(bytes.NewReader(content)); err != nil {
			return Settings{}, fmt.Errorf("config: read config file: %w", err)
		}
	}
	source, err := decodeConfig(v)
	if err != nil {
		return Settings{}, err
	}

	if v.InConfig("server.workspaceRoots") {
		if filepath.Dir(configPath) != filepath.Clean(trustedDirectory) {
			return Settings{}, errors.New("config: server.workspaceRoots requires the runtime data directory config")
		}
		if source.Server.WorkspaceRoots == nil {
			source.Server.WorkspaceRoots = []string{}
		}
	}
	if len(source.MCP.Executables) > 0 || len(source.Plugins.Catalogs) > 0 {
		// A launch-directory config can belong to an untrusted checkout.
		if filepath.Dir(configPath) != filepath.Clean(trustedDirectory) {
			return Settings{}, errors.New("config: mcp.executables and plugins.catalogs require the runtime data directory config")
		}
		seen := map[string]bool{}
		for i, path := range source.MCP.Executables {
			if !filepath.IsAbs(path) {
				return Settings{}, errors.New("config: mcp.executables and plugins.catalogs require absolute paths")
			}
			path = filepath.Clean(path)
			if seen[path] {
				return Settings{}, errors.New("config: duplicate executable")
			}
			seen[path] = true
			source.MCP.Executables[i] = path
		}
	}

	catalogs := make(map[string]string, len(source.Plugins.Catalogs))
	for _, entry := range source.Plugins.Catalogs {
		if !identity.ValidDeclarationID(entry.ID) || catalogs[entry.ID] != "" || entry.ID == releasecatalog.Distribution {
			return Settings{}, errors.New("config: invalid, reserved or duplicate plugin catalog id")
		}
		url, err := releasecatalog.CatalogURL(entry.URL)
		if err != nil {
			return Settings{}, fmt.Errorf("config: invalid plugin catalog %s: %w", entry.ID, err)
		}
		catalogs[entry.ID] = url
	}
	registry, err := loadManagedSecrets(ctx, trustedDirectory)
	if err != nil {
		return Settings{}, err
	}
	settings := Settings{
		ManagedSecrets:       registry,
		PluginCatalogs:       catalogs,
		MCPExecutables:       source.MCP.Executables,
		SandboxShell:         source.Sandbox.Shell,
		SandboxReadOnlyPaths: source.Sandbox.ReadOnlyPaths,
		Server:               source.Server,
	}
	if err := source.configureModels(&settings, cmp.Or(configPath, filepath.Join(trustedDirectory, configFile))); err != nil {
		return Settings{}, err
	}

	if source.ToolResultOffload.Enabled {
		if source.ToolResultOffload.Threshold <= 0 {
			return Settings{}, errors.New("config: toolResultOffload.threshold must be positive; use toolResultOffload.enabled: false to disable eviction")
		}
		settings.ToolResultOffloadThreshold = &source.ToolResultOffload.Threshold
	}
	return settings, nil
}

func readConfigFile(ctx context.Context, configDirectories []string) (string, []byte, error) {
	paths := make([]string, len(configDirectories))
	for index, directory := range configDirectories {
		if !filepath.IsAbs(directory) {
			return "", nil, fmt.Errorf("config: search directory %q must be absolute", directory)
		}
		paths[index] = filepath.Join(filepath.Clean(directory), configFile)
	}
	for _, path := range paths {
		content, err := filesystem.At(path).Read(ctx, maximumRuntimeConfigBytes)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", nil, fmt.Errorf("config: read %q: %w", path, err)
		}
		return path, content, nil
	}
	return "", nil, nil
}

func loadManagedSecrets(ctx context.Context, directory string) (secret.Registry, error) {
	if !filepath.IsAbs(directory) {
		return secret.Registry{}, nil
	}
	location := filesystem.At(filepath.Join(directory, "managed-secrets.json"))
	info, err := location.Lstat()
	if errors.Is(err, os.ErrNotExist) {
		return secret.Registry{}, nil
	}
	if err != nil {
		return secret.Registry{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return secret.Registry{}, errors.New("config: managed-secrets.json must be a private regular file")
	}
	content, err := location.Expect(info).Read(ctx, maximumRuntimeConfigBytes)
	if err != nil {
		return secret.Registry{}, fmt.Errorf("config: read managed-secrets.json: %w", err)
	}
	var grants []secret.Grant
	if err := json.Unmarshal(content, &grants, json.RejectUnknownMembers(true)); err != nil {
		return secret.Registry{}, errors.New("config: invalid managed-secrets.json")
	}
	return secret.NewRegistry(grants)
}

type configShape struct {
	Plugins struct {
		Catalogs []struct {
			ID  string `mapstructure:"id"`
			URL string `mapstructure:"url"`
		} `mapstructure:"catalogs"`
	} `mapstructure:"plugins"`
	MCP struct {
		Executables []string `mapstructure:"executables"`
	} `mapstructure:"mcp"`
	Provider          string                 `mapstructure:"provider"`
	Model             string                 `mapstructure:"model"`
	APIKey            string                 `mapstructure:"apiKey"`
	BaseURL           string                 `mapstructure:"baseUrl"`
	UtilityModel      string                 `mapstructure:"utilityModel"`
	ToolResultOffload toolResultOffloadShape `mapstructure:"toolResultOffload"`
	Sandbox           struct {
		Shell         bool     `mapstructure:"shell"`
		ReadOnlyPaths []string `mapstructure:"readOnlyPaths"`
	} `mapstructure:"sandbox"`
	Server Server `mapstructure:"server"`
}

type toolResultOffloadShape struct {
	Enabled   bool `mapstructure:"enabled"`
	Threshold int  `mapstructure:"threshold"`
}

func decodeConfig(v *viper.Viper) (configShape, error) {
	var shape configShape
	if err := v.UnmarshalExact(&shape); err != nil {
		return configShape{}, fmt.Errorf("config: decode configuration: %w", err)
	}
	return shape, nil
}
