package toolset

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/sdk/go/capture"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/frame/sdk/go"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

const readBufferBytes = 64 << 10

type trackedReader struct {
	next    fs.Reader
	tracker *readTracker
	root    *filesystemRoot
}

func (r trackedReader) Read(ctx context.Context, input fs.ReadInput) (fs.ReadOutput, error) {
	path, err := resolveRootPath(r.root, input.Path)
	if err != nil {
		return fs.ReadOutput{}, definiteFailure(ctx, fmt.Errorf("track read path: %w", err))
	}
	before, err := statReadableFile(r.root, path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fs.ReadOutput{}, definiteFailure(ctx, fmt.Errorf("track read %s: %w", input.Path, err))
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
		return fs.ReadOutput{}, definiteFailure(ctx, fmt.Errorf("track read %s: %w", input.Path, err))
	}
	// Matching path observations alone miss a replacement restored before
	// this check. Only the actual read can identify the bytes it consumed.
	read := contentFingerprint(result.SourceSHA256)
	if !exists || !filesystem.SameVersion(before, after.info) || read != after.fingerprint {
		r.tracker.forget(session, target)
		return fs.ReadOutput{}, definiteFailure(ctx, fmt.Errorf("track read %s: file changed while reading; read it again", input.Path))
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
			err = fmt.Errorf("inspect mutation paths before applying patch: %w", err)
			return toolcontract.Result{}, definiteFailure(ctx, err)
		}
		sessionID := executionctx.SessionID(ctx)
		admitted, blocked, err := admitMutationPaths(ctx, tr, root, sessionID, paths)
		if err != nil {
			return toolcontract.Result{}, definiteFailure(ctx, err)
		}
		if blocked != "" {
			failure, err := toolcontract.NewFailure(toolcontract.FailureConfig{
				Kind: toolcontract.FailureKindRejected, Output: toolcontract.NewTextOutput(blocked),
			})
			if err != nil {
				return toolcontract.Result{}, definiteFailure(ctx, err)
			}
			return toolcontract.Result{}, definiteFailure(ctx, failure)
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

// definiteFailure classifies a failure a decorator establishes itself: it
// changed nothing, unless the context ended, which leaves the outcome open.
func definiteFailure(ctx context.Context, cause error) error {
	if canceled := frame.ContextError(ctx); canceled != nil {
		return errors.Join(cause, canceled)
	}
	return pluginsdk.DefiniteToolFailure(cause)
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
		if errors.Is(err, errRuntimeReadFileTooLarge) {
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

func statReadableFile(root *filesystemRoot, path string) (os.FileInfo, error) {
	info, err := root.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("unsupported file mode %s", info.Mode().Type())
	}
	if info.Size() > maxRuntimeReadFileBytes {
		return nil, fmt.Errorf("%w: file uses %d bytes", errRuntimeReadFileTooLarge, info.Size())
	}
	return info, nil
}

func observeFile(ctx context.Context, root *filesystemRoot, path string) (_ fingerprintObservation, exists bool, err error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return fingerprintObservation{}, false, cause
	}
	preflight, err := statReadableFile(root, path)
	if errors.Is(err, os.ErrNotExist) {
		return fingerprintObservation{}, false, nil
	}
	if err != nil {
		return fingerprintObservation{}, false, err
	}
	file, before, err := filesystem.OpenFileAtExpected(root.Root, path, preflight, maxRuntimeReadFileBytes)
	if err != nil {
		if errors.Is(err, filesystem.ErrFileTooLarge) {
			return fingerprintObservation{}, false, fmt.Errorf("%w: file grew while opening: %w", errRuntimeReadFileTooLarge, err)
		}
		return fingerprintObservation{}, false, err
	}
	defer func() {
		err = errors.Join(err, file.Close())
	}()
	fingerprint, err := fingerprintContent(ctx, file)
	if err != nil {
		return fingerprintObservation{}, false, err
	}
	after, err := file.Stat()
	if err != nil {
		return fingerprintObservation{}, false, err
	}
	current, err := root.Stat(path)
	if err != nil {
		return fingerprintObservation{}, false, fmt.Errorf("file changed while fingerprinting: %w", err)
	}
	if !filesystem.SameVersion(before, after) || !filesystem.SameVersion(after, current) {
		return fingerprintObservation{}, false, errors.New("file changed while fingerprinting")
	}
	return fingerprintObservation{fingerprint: fingerprint, info: current}, true, nil
}

func fingerprintContent(ctx context.Context, file io.Reader) (contentFingerprint, error) {
	hash := sha256.New()
	contextReader, err := capture.NewReader(ctx, file)
	if err != nil {
		return contentFingerprint{}, err
	}
	written, err := io.CopyBuffer(hash, io.LimitReader(contextReader, maxRuntimeReadFileBytes+1), make([]byte, readBufferBytes))
	if err != nil {
		return contentFingerprint{}, err
	}
	if written > maxRuntimeReadFileBytes {
		return contentFingerprint{}, fmt.Errorf("%w: file grew while fingerprinting", errRuntimeReadFileTooLarge)
	}
	var fingerprint contentFingerprint
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint, nil
}
