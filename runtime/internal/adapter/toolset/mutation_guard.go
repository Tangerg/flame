package toolset

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/repository"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

type mutationTool interface {
	toolcontract.Tool
	fs.MutationPathReporter
}

type fileMutations struct {
	root         *os.Root
	access       *fileAccess
	intelligence CodeIntelligence
	executor     *fs.LocalExecutor
}

func (m fileMutations) tool(op mutationTool, text toolCopy) (toolcontract.Tool, error) {
	described, err := describe(op, text)
	if err != nil {
		return nil, err
	}
	return decorateCall(described, func(ctx context.Context, next toolcontract.Caller, invocation toolcontract.Invocation) (toolcontract.Result, error) {
		paths, err := op.MutationPaths([]byte(invocation.Arguments()))
		if err != nil {
			return toolcontract.Result{}, fmt.Errorf("inspect mutation paths: %w", err)
		}
		return m.change(ctx, paths, next, invocation)
	}), nil
}

func (m fileMutations) change(ctx context.Context, paths []string, next toolcontract.Caller, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	keys := make([]string, len(paths))
	for i, path := range paths {
		relative, err := resolveRootPath(m.root, path)
		if errors.Is(err, fs.ErrPathOutsideRoot) {
			return toolcontract.Result{}, rejected(fmt.Sprintf("%s is outside the workspace; file tools change only files inside it.", path))
		}
		if err != nil {
			return toolcontract.Result{}, rejected(fmt.Sprintf("%s cannot be resolved safely: %v", path, err))
		}
		keys[i] = filepath.Join(m.root.Name(), relative)
		// Git metadata can install executable hooks, even in a workspace that permits edits.
		if repository.InMetadata(keys[i]) {
			return toolcontract.Result{}, rejected(fmt.Sprintf("%s is inside %s, which file tools cannot change; use git through shell instead.", path, repository.MetadataDirectory))
		}
	}
	release, err := m.access.locks.AcquireAll(ctx, keys...)
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer release()

	session := executionctx.SessionID(ctx)
	targets := make([]mutationTarget, len(paths))
	for i, path := range paths {
		target, err := m.admit(ctx, session, path, keys[i])
		if err != nil {
			return toolcontract.Result{}, err
		}
		targets[i] = target
	}
	out, err := m.apply(ctx, paths, next, invocation)
	if !errors.Is(err, fs.ErrMutationRejected) {
		// A failed patch can still commit some files. Keep an unchanged read
		// in place, never grant one that a session or workspace reset revoked.
		for _, target := range targets {
			if !target.unchanged(ctx) {
				m.access.forget(session, target.key)
			}
		}
	}
	return out, err
}

type mutationTarget struct {
	key      string
	location filesystem.Location
	before   *fileObservation
}

func (m fileMutations) admit(ctx context.Context, session identity.SessionID, path, key string) (mutationTarget, error) {
	// A directory symlink can move while a different call holds the lock.
	relative, err := resolveRootPath(m.root, path)
	if err != nil {
		return mutationTarget{}, fmt.Errorf("resolve mutation path: %w", err)
	}
	if filepath.Join(m.root.Name(), relative) != key {
		return mutationTarget{}, rejected(path + " moved while waiting for another operation. Read it again before changing it.")
	}
	location := filesystem.In(m.root, relative)
	current, err := observeFile(ctx, location)
	if errors.Is(err, os.ErrNotExist) && !errors.Is(err, filesystem.ErrChanged) {
		return mutationTarget{key: key, location: location}, nil
	}
	if errors.Is(err, filesystem.ErrFileTooLarge) {
		return mutationTarget{}, rejected(fmt.Sprintf("%s is over the %d MiB read limit, so its contents cannot be confirmed before a change.", path, maxRuntimeReadFileBytes/filesystem.MiB))
	}
	if err != nil {
		return mutationTarget{}, fmt.Errorf("fingerprint mutation path %s: %w", path, err)
	}
	read, ok := m.access.lookup(session, key)
	if !ok {
		return mutationTarget{}, rejected("Use the read tool on " + path + " before changing it.")
	}
	if read != current.fingerprint {
		return mutationTarget{}, rejected(path + " changed since you last read it. Use the read tool again before changing it.")
	}
	return mutationTarget{key: key, location: location, before: current}, nil
}

func (t mutationTarget) unchanged(ctx context.Context) bool {
	if t.before == nil {
		return false
	}
	info, err := t.location.Stat()
	if err != nil || info.Size() != t.before.size {
		return false
	}
	after, err := observeFile(ctx, t.location.Expect(info))
	return err == nil && after.fingerprint == t.before.fingerprint
}

func rejected(reason string) error {
	return toolcontract.FailureFromCause(toolcontract.FailureKindRejected, errors.New(reason))
}
