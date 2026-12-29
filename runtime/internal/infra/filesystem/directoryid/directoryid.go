// Package directoryid names a directory so that another one in its place has
// another name.
package directoryid

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

// Bind records both the canonical address and the directory that occupies it.
func Bind(path string) (session.Workspace, error) {
	resolved, err := filesystem.CanonicalDirectory(path)
	if err != nil {
		return session.Workspace{}, err
	}
	id, err := Of(resolved)
	if err != nil {
		return session.Workspace{}, err
	}
	return session.NewWorkspace(id, resolved)
}

var ErrChanged = errors.New("the workspace directory has changed")

// Verify is for consumers that need to hand a path to another program.
// For operations on an open root, use OpenRoot.
func Verify(bound session.Workspace) error {
	current, err := Bind(bound.Path())
	switch {
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOTDIR),
		errors.Is(err, filesystem.ErrNotDirectory), errors.Is(err, filesystem.ErrChanged):
		return fmt.Errorf("%w: %w", ErrChanged, err)
	case err != nil:
		return err
	case current != bound:
		return ErrChanged
	default:
		return nil
	}
}

// Of names the directory at a canonical path. The path is part of the name: a
// rename must never carry the authority of a directory to another path.
func Of(canonical string) (string, error) { return of(canonical, filesystem.At(canonical)) }

// OpenRoot checks the handle that will service the request. Looking up
// its path again could find a different directory.
func OpenRoot(bound session.Workspace) (*os.Root, error) {
	handle, err := os.OpenRoot(bound.Path())
	if err != nil {
		return nil, err
	}
	id, err := OfRoot(handle)
	if err != nil {
		return nil, errors.Join(err, handle.Close())
	}
	if id != bound.ID() {
		return nil, errors.Join(ErrChanged, handle.Close())
	}
	return handle, nil
}

// OfRoot names the directory that root has open. Looking its path up again could
// find another one.
func OfRoot(root *os.Root) (string, error) { return of(root.Name(), filesystem.In(root, ".")) }

func of(canonical string, location filesystem.Location) (_ string, err error) {
	directory, err := location.OpenDirectory()
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, directory.Close()) }()
	id, err := directory.ID()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(canonical+"\x00"+id))), nil
}
