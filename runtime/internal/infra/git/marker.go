package git

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// MetadataDirectory is where a working tree keeps repository state; a linked
// worktree or a submodule records it as a file that names the directory.
const MetadataDirectory = ".git"

const (
	markerLinkPrefix = "gitdir: "
	maxMarkerBytes   = 1 << 20
)

// FindMarker returns the closest Git marker at dir or above it, or "" when there
// is none. An uninspectable directory is an error, not an absence: walking past
// the real root would key hook trust and the document cascade to a different one.
func FindMarker(dir string) (string, error) {
	for current := filepath.Clean(dir); ; {
		marker := filepath.Join(current, MetadataDirectory)
		switch _, err := os.Stat(marker); {
		case err == nil:
			return marker, nil
		case !errors.Is(err, os.ErrNotExist):
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", nil
		}
		current = parent
	}
}

func hasRepository(dir string) (bool, error) {
	marker, err := FindMarker(dir)
	return err == nil && marker != "" && !leadsNowhere(marker), err
}

// Git words this case differently between releases, and fails with the same
// status as a repository it refuses. Only absence is judged here: anything else
// is left for Git to report.
func leadsNowhere(marker string) bool {
	directory := marker
	if info, err := os.Stat(marker); err == nil && info.Mode().IsRegular() {
		target, linked := readMarkerLink(marker)
		if !linked {
			return false
		}
		directory = target
	}
	_, err := os.Lstat(filepath.Join(directory, "HEAD"))
	return errors.Is(err, os.ErrNotExist)
}

func readMarkerLink(marker string) (string, bool) {
	file, err := os.Open(marker)
	if err != nil {
		return "", false
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxMarkerBytes))
	target, linked := strings.CutPrefix(strings.TrimRight(string(content), "\r\n"), markerLinkPrefix)
	if err != nil || !linked || target == "" {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(marker), target)
	}
	return target, true
}
