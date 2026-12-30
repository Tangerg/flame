package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

// Command owns its private home until Close, independently of the workspace.
type Command struct {
	Dir  string
	Name string
	Args []string
	Env  []string
	home string
}

// Close releases scratch files after the command and its descendants have stopped.
func (c Command) Close() error {
	if c.home == "" {
		return nil
	}
	if err := os.RemoveAll(c.home); err != nil {
		return fmt.Errorf("sandbox: remove command home: %w", err)
	}
	return nil
}

// A Confiner with no hidden home allows reads only from the explicit roots
// and the system paths needed to launch a check.
type Confiner struct {
	readOnlyPaths []string
	hiddenHome    string
}

func Available() bool { return checkBackend() == nil }

// NewConfiner prepares the shell policy that hides the user's home.
func NewConfiner(userHome string, readOnlyPaths []string) (*Confiner, error) {
	return Config{UserHome: userHome, ReadOnlyPaths: readOnlyPaths}.confiner()
}

func (config Config) confiner() (*Confiner, error) {
	if err := checkBackend(); err != nil {
		return nil, err
	}
	paths, err := resolveReadOnlyPaths(config.ReadOnlyPaths)
	if err != nil {
		return nil, err
	}
	c := &Confiner{readOnlyPaths: paths}
	if !config.RestrictReads {
		c.hiddenHome, err = resolveHiddenHome(config.UserHome)
		if err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Prepare allocates a private command home. Close the returned command after
// its process group stops, including when the command fails to start.
func (c *Confiner) Prepare(root, executable string, args []string) (Command, error) {
	if !filepath.IsAbs(executable) {
		return Command{}, errors.New("sandbox: executable must be absolute")
	}
	realRoot, err := filesystem.CanonicalDirectory(root)
	if err != nil {
		return Command{}, fmt.Errorf("sandbox: resolve root: %w", err)
	}
	return c.command(realRoot, executable, args)
}

func resolveReadOnlyPaths(in []string) ([]string, error) {
	paths := make([]string, 0, len(in))
	for _, value := range in {
		if value == "" {
			continue
		}
		if !filepath.IsAbs(value) {
			return nil, fmt.Errorf("sandbox: read-only path %q must be absolute", value)
		}
		realPath, err := filepath.EvalSymlinks(value)
		if err != nil {
			return nil, fmt.Errorf("sandbox: resolve read-only path %q: %w", value, err)
		}
		paths = append(paths, realPath)
	}
	return paths, nil
}

func resolveHiddenHome(userHome string) (string, error) {
	if userHome == "" {
		return "", errors.New("sandbox: user home is required")
	}
	if !filepath.IsAbs(userHome) {
		return "", errors.New("sandbox: user home must be absolute")
	}
	realHome, err := filepath.EvalSymlinks(userHome)
	if err != nil {
		return "", fmt.Errorf("sandbox: resolve user home %q: %w", userHome, err)
	}
	return realHome, nil
}
