package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/bootstrap"
	"github.com/Tangerg/flame/runtime/internal/config"
)

type runtimePaths struct {
	userHome        string
	dataDirectory   localruntime.DataDirectory
	launchDirectory string
}

func resolveRuntimePaths() (runtimePaths, error) {
	userHome, err := os.UserHomeDir()
	if err != nil {
		return runtimePaths{}, fmt.Errorf("runtime: locate user home: %w", err)
	}
	launchDirectory, err := os.Getwd()
	if err != nil {
		return runtimePaths{}, fmt.Errorf("runtime: locate launch directory: %w", err)
	}
	productRoot, err := localruntime.ProductRoot()
	if err != nil {
		return runtimePaths{}, fmt.Errorf("runtime: %w", err)
	}
	dataDirectory, err := localruntime.DataDirectoryUnder(productRoot)
	if err != nil {
		return runtimePaths{}, fmt.Errorf("runtime: %w", err)
	}
	return runtimePaths{
		userHome:        userHome,
		dataDirectory:   dataDirectory,
		launchDirectory: launchDirectory,
	}, nil
}

func bootstrapRuntime(ctx context.Context) (_ *bootstrap.Instance, _ config.Settings, _ runtimePaths, err error) {
	paths, err := resolveRuntimePaths()
	if err != nil {
		return nil, config.Settings{}, runtimePaths{}, err
	}
	instance, settings, err := bootstrap.OpenInstance(ctx, bootstrap.InstanceConfig{
		UserHome:             paths.userHome,
		DefaultWorkspacePath: paths.userHome,
		DataDirectory:        paths.dataDirectory.Path(),
		ConfigDirectories: []string{
			filepath.Join(paths.launchDirectory, "config"),
			paths.dataDirectory.Path(),
		},
		ServerInfo: protocol.ServerInfo{
			Name:    identity.ProductName,
			Version: resolvedVersion(),
		},
	})
	return instance, settings, paths, err
}
