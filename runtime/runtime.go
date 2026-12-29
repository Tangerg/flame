package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Tangerg/flame/runtime/internal/bootstrap"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	frame "github.com/Tangerg/frame/sdk/go"
)

var (
	ErrClosed = errors.New("runtime: closed")
)

type Config struct {
	DataDirectory        string
	DefaultWorkspacePath string
	UserHomePath         string
	ConfigDirectories    []string
}

type Runtime struct {
	instance *bootstrap.Instance
}

func Open(ctx context.Context, cfg Config) (*Runtime, error) {
	resolved, err := cfg.withDefaults()
	if err != nil {
		return nil, err
	}
	instance, _, err := bootstrap.OpenInstance(ctx, bootstrap.InstanceConfig{
		UserHome:             resolved.UserHomePath,
		DefaultWorkspacePath: resolved.DefaultWorkspacePath,
		DataDirectory:        resolved.DataDirectory,
		ConfigDirectories:    resolved.ConfigDirectories,
	})
	if err != nil {
		return nil, err
	}
	return &Runtime{instance: instance}, nil
}

func (c Config) withDefaults() (Config, error) {
	if c.UserHomePath == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return Config{}, fmt.Errorf("runtime: locate user home: %w", err)
		}
		c.UserHomePath = userHome
	}
	if c.DefaultWorkspacePath == "" {
		c.DefaultWorkspacePath = c.UserHomePath
	}
	if len(c.ConfigDirectories) == 0 {
		c.ConfigDirectories = []string{c.DataDirectory}
	}
	return c, nil
}

func (r *Runtime) endpoint(ctx context.Context) (*delivery.Endpoint, error) {
	if r == nil || r.instance == nil {
		return nil, ErrClosed
	}
	endpoint := r.instance.Endpoint()
	if endpoint == nil || endpoint.Draining() {
		return nil, ErrClosed
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	return endpoint, nil
}

func (r *Runtime) Close() error {
	if r == nil || r.instance == nil {
		return nil
	}
	return r.instance.Close()
}

func (r *Runtime) Shutdown(ctx context.Context) error {
	if r == nil || r.instance == nil {
		return nil
	}
	return r.instance.Shutdown(ctx)
}
