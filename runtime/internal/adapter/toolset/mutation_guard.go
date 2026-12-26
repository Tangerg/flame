package toolset

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

type trackedReader struct {
	next    fs.Reader
	tracker *readTracker
	root    *filesystemRoot
}

func (r trackedReader) Read(ctx context.Context, input fs.ReadInput) (fs.ReadOutput, error) {
	path, err := resolveRootPath(r.root, input.Path)
	if err != nil {
		return fs.ReadOutput{}, fmt.Errorf("track read path: %w", err)
	}
	before, err := r.root.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fs.ReadOutput{}, fmt.Errorf("track read %s: %w", input.Path, err)
	}
	result, err := r.next.Read(ctx, input)
	if err != nil {
		return fs.ReadOutput{}, err
	}
	session := executionctx.SessionID(ctx)
	target := filepath.Join(r.root.identity, path)
	after, exists, err := observeFile(ctx, r.root, path)
	if err != nil {
		r.tracker.forget(session, target)
		return fs.ReadOutput{}, fmt.Errorf("track read %s: %w", input.Path, err)
	}
	// Matching path observations alone miss a replacement restored before
	// this check. Only the actual read can identify the bytes it consumed.
	read := contentFingerprint(result.SourceSHA256)
	if !exists || !filesystem.SameVersion(before, after.info) || read != after.fingerprint {
		r.tracker.forget(session, target)
		return fs.ReadOutput{}, fmt.Errorf("track read %s: file changed while reading; read it again", input.Path)
	}
	if !readAuthorityWithheld(ctx) {
		r.tracker.record(session, target, read)
	}
	return result, nil
}

func withMutationGuard(inner toolcontract.Tool, tr *readTracker, root *filesystemRoot) toolcontract.Tool {
	if tr == nil {
		return inner
	}
	return decorateCall(inner, func(ctx context.Context, next toolcontract.Caller, invocation toolcontract.Invocation) (toolcontract.Result, error) {
		paths, err := mutationPaths(inner, invocation)
		if err != nil {
			return toolcontract.Result{}, fmt.Errorf("inspect mutation paths before applying patch: %w", err)
		}
		sessionID := executionctx.SessionID(ctx)
		admitted, blocked, err := admitMutationPaths(ctx, tr, root, sessionID, paths)
		if err != nil {
			return toolcontract.Result{}, err
		}
		if blocked != "" {
			return toolcontract.Result{}, rejected(blocked)
		}
		// A change spends the read it relied on, so a concurrent change of the
		// same file must read again.
		for _, path := range admitted {
			tr.forget(sessionID, path.target)
		}
		result, err := next.Call(ctx, invocation)
		restoreUnchangedReads(ctx, tr, root, sessionID, admitted)
		return result, err
	})
}

type admittedMutation struct {
	target   string
	relative string
	// read is the content the session last read, absent for a file the change creates.
	read *contentFingerprint
}

// A change that failed or rewrote nothing leaves the bytes the session read,
// so that read still describes the file.
func restoreUnchangedReads(ctx context.Context, tr *readTracker, root *filesystemRoot, sessionID identity.SessionID, admitted []admittedMutation) {
	for _, path := range admitted {
		if path.read == nil {
			continue
		}
		observation, exists, err := observeFile(ctx, root, path.relative)
		if err == nil && exists && observation.fingerprint == *path.read {
			tr.record(sessionID, path.target, *path.read)
		}
	}
}

func rejected(reason string) error {
	return toolcontract.FailureFromCause(toolcontract.FailureKindRejected, errors.New(reason))
}

func admitMutationPaths(ctx context.Context, tr *readTracker, root *filesystemRoot, sessionID identity.SessionID, paths []string) ([]admittedMutation, string, error) {
	admitted := make([]admittedMutation, 0, len(paths))
	for _, path := range paths {
		relative, err := resolveRootPath(root, path)
		if err != nil {
			return nil, "", fmt.Errorf("resolve mutation path: %w", err)
		}
		target := filepath.Join(root.identity, relative)
		observation, exists, err := observeFile(ctx, root, relative)
		if errors.Is(err, filesystem.ErrFileTooLarge) {
			return nil, unreadableMutationMessage(path), nil
		}
		if err != nil {
			return nil, "", fmt.Errorf("fingerprint mutation path %s: %w", path, err)
		}
		if !exists {
			admitted = append(admitted, admittedMutation{target: target, relative: relative})
			continue
		}
		if verdict := tr.check(sessionID, target, observation.fingerprint); !verdict.allowed() {
			return nil, mutationGuardMessage(verdict, path), nil
		}
		admitted = append(admitted, admittedMutation{target: target, relative: relative, read: &observation.fingerprint})
	}
	return admitted, "", nil
}

func mutationGuardMessage(verdict guardVerdict, path string) string {
	switch verdict {
	case contentChanged:
		return path + " changed since you last read it. Read it again before changing it."
	default:
		return "Read " + path + " before changing it."
	}
}

func unreadableMutationMessage(path string) string {
	return fmt.Sprintf(
		"%s is over the %d MiB read limit, so its contents cannot be confirmed before a change.",
		path, maxRuntimeReadFileBytes/filesystem.MiB,
	)
}

type fingerprintObservation struct {
	fingerprint contentFingerprint
	info        os.FileInfo
}

func observeFile(ctx context.Context, root *filesystemRoot, path string) (_ fingerprintObservation, exists bool, err error) {
	file, err := filesystem.In(root.Root, path).Open(maxRuntimeReadFileBytes)
	if errors.Is(err, os.ErrNotExist) {
		return fingerprintObservation{}, false, nil
	}
	if err != nil {
		return fingerprintObservation{}, false, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	hash := sha256.New()
	if err := file.CopyTo(ctx, hash); err != nil {
		return fingerprintObservation{}, false, err
	}
	return fingerprintObservation{fingerprint: contentFingerprint(hash.Sum(nil)), info: file.Info()}, true, nil
}
