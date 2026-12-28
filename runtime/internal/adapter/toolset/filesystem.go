package toolset

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

func openFilesystem(directory session.Workspace) (*os.Root, *fs.LocalExecutor, func() error, error) {
	root, err := workspaceadapter.OpenRoot(directory)
	if err != nil {
		return nil, nil, nil, err
	}
	executor, err := fs.NewLocalExecutor(root)
	if err != nil {
		return nil, nil, nil, errors.Join(err, root.Close())
	}
	release := sync.OnceValue(func() error { return errors.Join(executor.Close(), root.Close()) })
	return root, executor, release, nil
}

func rootRelative(root string, path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		return "", errors.New("toolset: use an absolute or workspace-relative path instead of home shorthand")
	}
	if filepath.IsAbs(path) {
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return "", err
		}
		path = relative
	}
	if path == "" || !filepath.IsLocal(path) {
		return "", fmt.Errorf("%w: %q", fs.ErrPathOutsideRoot, path)
	}
	return filepath.Clean(path), nil
}

func resolveRootPath(root *os.Root, path string) (string, error) {
	path, err := rootRelative(root.Name(), path)
	if err != nil {
		return "", err
	}
	pending := strings.Split(path, string(filepath.Separator))
	resolved := "."
	links := 0
	for len(pending) > 0 {
		part := pending[0]
		pending = pending[1:]
		candidate := filepath.Join(resolved, part)
		if !filepath.IsLocal(candidate) {
			return "", fs.ErrPathOutsideRoot
		}
		info, err := root.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			resolved = candidate
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			resolved = candidate
			continue
		}
		links++
		if links > filesystem.MaxSymlinks {
			return "", fmt.Errorf("toolset: resolve %q: %w", path, syscall.ELOOP)
		}
		target, err := root.Readlink(candidate)
		if err != nil {
			return "", err
		}
		if filepath.IsAbs(target) {
			return "", fs.ErrPathOutsideRoot
		}
		pending = append(strings.Split(target, string(filepath.Separator)), pending...)
	}
	return resolved, nil
}

// Git-backed search and LSP address workspaces by pathname. They cannot use a
// detached directory handle, so never publish their observations as if they
// described this manifest's directory after its name is rebound.
func verifyWorkspacePath(root *os.Root) error {
	opened, err := root.Stat(".")
	if err != nil {
		return err
	}
	return filesystem.At(root.Name()).Expect(opened).Verify()
}

func withWorkspacePath(inner toolcontract.Tool, root *os.Root) toolcontract.Tool {
	return decorateCall(inner, func(ctx context.Context, next toolcontract.Caller, invocation toolcontract.Invocation) (toolcontract.Result, error) {
		if err := verifyWorkspacePath(root); err != nil {
			return toolcontract.Result{}, err
		}
		out, err := next.Call(ctx, invocation)
		if err != nil {
			return out, err
		}
		return out, verifyWorkspacePath(root)
	})
}
