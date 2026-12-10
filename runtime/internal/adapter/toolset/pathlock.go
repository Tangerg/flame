package toolset

import (
	"context"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/keylock"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func withPathLock(inner toolcontract.Tool, paths func(toolcontract.Invocation) ([]string, error), locker *keylock.Set, root *filesystemRoot) toolcontract.Tool {
	return decorateCall(inner, func(ctx context.Context, next toolcontract.Caller, invocation toolcontract.Invocation) (toolcontract.Result, error) {
		requested, err := paths(invocation)
		if err != nil {
			return toolcontract.Result{}, beforeCallFailure(ctx, err)
		}
		locked := make([]string, 0, len(requested))
		for _, path := range cleanPathList(requested) {
			resolved, err := resolveRootPath(root, path)
			if err != nil {
				return toolcontract.Result{}, beforeCallFailure(ctx, err)
			}
			locked = append(locked, filepath.Join(root.identity, resolved))
		}
		release, err := locker.AcquireAll(ctx, cleanPathList(locked)...)
		if err != nil {
			return toolcontract.Result{}, beforeCallFailure(ctx, err)
		}
		defer release()
		return next.Call(ctx, invocation)
	})
}
