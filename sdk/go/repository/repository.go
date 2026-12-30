// Package repository finds the working tree of a directory without asking Git.
package repository

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

// MetadataDirectory is where a working tree keeps repository state; a linked
// worktree or a submodule records it as a file that names the directory.
const MetadataDirectory = ".git"

// InMetadata reports whether a resolved path names a Git marker or a file under one.
func InMetadata(path string) bool {
	for name := range strings.SplitSeq(filepath.ToSlash(path), "/") {
		if name == MetadataDirectory {
			return true
		}
	}
	return false
}

// Marker is the closest metadata directory at or above a directory, or "" when
// there is none. An uninspectable directory is an error, not an absence: walking
// past the real root would bind trust and instructions to a different one.
func Marker(directory string) (string, error) {
	for current := filepath.Clean(directory); ; {
		marker := filepath.Join(current, MetadataDirectory)
		switch _, err := os.Stat(marker); {
		case err == nil:
			return marker, nil
		case !errors.Is(err, fs.ErrNotExist):
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", nil
		}
		current = parent
	}
}

// Root is the directory with the closest marker, or the directory itself.
func Root(directory string) (string, error) {
	marker, err := Marker(directory)
	if err != nil {
		return "", err
	}
	if marker == "" {
		return filepath.Clean(directory), nil
	}
	return filepath.Dir(marker), nil
}

// Descent lists the directories on the way from a root down to a directory
// inside it, with both ends.
func Descent(root, directory string) ([]string, error) {
	relative, inside := filesystem.RelativeTo(root, directory)
	if !inside {
		return nil, fmt.Errorf("repository: %q is not inside %q", directory, root)
	}
	current := filepath.Clean(root)
	directories := []string{current}
	if relative == "." {
		return directories, nil
	}
	for name := range strings.SplitSeq(relative, string(filepath.Separator)) {
		current = filepath.Join(current, name)
		directories = append(directories, current)
	}
	return directories, nil
}
