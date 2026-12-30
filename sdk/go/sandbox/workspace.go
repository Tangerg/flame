package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	toolshell "github.com/Tangerg/scope/tools/shell"
)

var (
	ErrShutdown    = errors.New("sandbox: workspace is shut down")
	ErrUnavailable = errkind.New("sandbox: command isolation is unavailable on this platform")
)

type Config struct {
	BaseDir       string
	UserHome      string
	ReadOnlyPaths []string
	RestrictReads bool
}

type Workspace struct {
	mu       sync.RWMutex
	dir      string
	confiner *Confiner
}

var _ toolshell.Executor = (*Workspace)(nil)

// RunInPlace confines a command to a workspace whose lifecycle the caller owns.
func RunInPlace(ctx context.Context, config Config, path string, input toolshell.Input) (toolshell.Output, error) {
	confiner, err := config.confiner()
	if err != nil {
		return toolshell.Output{}, err
	}
	return confiner.run(ctx, path, input)
}

func New(ctx context.Context, config Config, source string) (*Workspace, error) {
	if ctx == nil {
		return nil, errors.New("sandbox: context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	confiner, err := config.confiner()
	if err != nil {
		return nil, err
	}
	if config.BaseDir == "" {
		return nil, errors.New("sandbox: base directory is required")
	}
	if !filepath.IsAbs(config.BaseDir) {
		return nil, errors.New("sandbox: base directory must be absolute")
	}
	if err := os.MkdirAll(config.BaseDir, filesystem.PrivateDirectoryMode); err != nil {
		return nil, fmt.Errorf("sandbox: create base directory: %w", err)
	}
	dir, err := os.MkdirTemp(config.BaseDir, "workspace-")
	if err != nil {
		return nil, fmt.Errorf("sandbox: create workspace: %w", err)
	}
	if source != "" {
		if err := copyTree(ctx, source, dir); err != nil {
			return nil, errors.Join(fmt.Errorf("sandbox: copy source: %w", err), os.RemoveAll(dir))
		}
	}
	return &Workspace{dir: dir, confiner: confiner}, nil
}

func (w *Workspace) Path() (string, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.dir == "" {
		return "", ErrShutdown
	}
	return w.dir, nil
}

func (w *Workspace) Run(ctx context.Context, input toolshell.Input) (toolshell.Output, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.dir == "" {
		return toolshell.Output{}, ErrShutdown
	}
	return w.confiner.run(ctx, w.dir, input)
}

func (w *Workspace) Shutdown() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dir == "" {
		return nil
	}
	if err := os.RemoveAll(w.dir); err != nil {
		return fmt.Errorf("sandbox: remove workspace: %w", err)
	}
	w.dir = ""
	return nil
}
