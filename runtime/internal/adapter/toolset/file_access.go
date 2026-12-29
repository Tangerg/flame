package toolset

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/keylock"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/tools/fs"
)

// All tool manifests of a Runtime share the same path locks and session reads.
type fileAccess struct {
	locks *keylock.Set
	mu    sync.Mutex
	seen  map[identity.SessionID]map[string]contentFingerprint
}

type contentFingerprint [sha256.Size]byte

func newFileAccess() *fileAccess {
	return &fileAccess{
		locks: keylock.NewSet(),
		seen:  make(map[identity.SessionID]map[string]contentFingerprint),
	}
}

func (r *fileAccess) record(session identity.SessionID, path string, fingerprint contentFingerprint) {
	r.mu.Lock()
	defer r.mu.Unlock()
	paths := r.seen[session]
	if paths == nil {
		paths = make(map[string]contentFingerprint)
		r.seen[session] = paths
	}
	paths[path] = fingerprint
}

func (r *fileAccess) lookup(session identity.SessionID, path string) (contentFingerprint, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fingerprint, ok := r.seen[session][path]
	return fingerprint, ok
}

func (r *fileAccess) forget(session identity.SessionID, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	paths := r.seen[session]
	delete(paths, path)
	if len(paths) == 0 {
		delete(r.seen, session)
	}
}

func (r *fileAccess) forgetSession(session identity.SessionID) {
	r.mu.Lock()
	delete(r.seen, session)
	r.mu.Unlock()
}

func (r *fileAccess) forgetWorkspace(root string) {
	if root == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for session, paths := range r.seen {
		for path := range paths {
			if _, inside := filesystem.RelativeTo(root, path); inside {
				delete(paths, path)
			}
		}
		if len(paths) == 0 {
			delete(r.seen, session)
		}
	}
}

type trackedReader struct {
	root   *os.Root
	access *fileAccess
	next   fs.Reader
}

func (r trackedReader) Read(ctx context.Context, input fs.ReadInput) (fs.ReadOutput, error) {
	path, err := resolveRootPath(r.root, input.Path)
	if err != nil {
		return fs.ReadOutput{}, fmt.Errorf("track read path: %w", err)
	}
	target := filepath.Join(r.root.Name(), path)
	release, err := r.access.locks.Acquire(ctx, target)
	if err != nil {
		return fs.ReadOutput{}, err
	}
	defer release()

	location := filesystem.In(r.root, path)
	before, err := location.Stat()
	if err != nil {
		return fs.ReadOutput{}, fmt.Errorf("track read %s: %w", input.Path, err)
	}
	result, err := r.next.Read(ctx, input)
	if err != nil {
		return fs.ReadOutput{}, err
	}
	session := executionctx.SessionID(ctx)
	after, err := observeFile(ctx, location.Expect(before))
	if err != nil {
		r.access.forget(session, target)
		return fs.ReadOutput{}, fmt.Errorf("track read %s: %w", input.Path, err)
	}
	// Matching path observations alone miss a replacement restored before
	// this check. Only the actual read can identify the bytes it consumed.
	read := contentFingerprint(result.SourceSHA256)
	if read != after.fingerprint {
		r.access.forget(session, target)
		return fs.ReadOutput{}, fmt.Errorf("track read %s: file changed while reading; read it again", input.Path)
	}
	if !readAuthorityWithheld(ctx) {
		r.access.record(session, target, read)
	}
	return result, nil
}

type fileObservation struct {
	fingerprint contentFingerprint
	size        int64
}

func observeFile(ctx context.Context, location filesystem.Location) (_ *fileObservation, err error) {
	file, err := location.Open(maxRuntimeReadFileBytes)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	hash := sha256.New()
	if err := file.CopyTo(ctx, hash); err != nil {
		return nil, err
	}
	return &fileObservation{fingerprint: contentFingerprint(hash.Sum(nil)), size: file.Info().Size()}, nil
}
