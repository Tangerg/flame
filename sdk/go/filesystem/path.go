package filesystem

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var (
	ErrAbsolutePathRequired = errors.New("filesystem: absolute path required")
	// ErrOutside means that a path leads out of the directory it must stay in.
	ErrOutside = errors.New("filesystem: the path leads out of its directory")
)

const resolveOperation = "resolve"

// MaxSymlinks matches Linux MAXSYMLINKS so in-process resolution refuses
// exactly the chains the kernel would.
const MaxSymlinks = 40

// CanonicalPath is the physical spelling of an absolute path, whether or not
// something is there.
func CanonicalPath(path string) (string, error) {
	return canonicalPath(path, nil)
}

// CanonicalPathWithLinkParents also reports the physical containing directory of
// each symbolic link traversed. Replacing an entry there can redirect the path
// without changing the final target or its containing directory.
func CanonicalPathWithLinkParents(path string) (string, []string, error) {
	var parents []string
	resolved, err := canonicalPath(path, &parents)
	return resolved, parents, err
}

// CanonicalDirectory is the physical path of a directory that exists.
func CanonicalDirectory(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", ErrAbsolutePathRequired
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", ErrNotDirectory
	}
	return CanonicalPath(path)
}

// ResolvePath is [CanonicalPath] for a path that may be relative to a directory.
func ResolvePath(directory, path string) (string, error) {
	if filepath.IsAbs(path) {
		return CanonicalPath(path)
	}
	if !filepath.IsAbs(directory) {
		return "", ErrAbsolutePathRequired
	}
	if filepath.VolumeName(path) != "" || path != "" && os.IsPathSeparator(path[0]) {
		return "", fmt.Errorf("filesystem: %q is relative to a volume", path)
	}
	// Cleaning before following symlinks changes what a subsequent .. names.
	return CanonicalPath(directory + string(filepath.Separator) + path)
}

// Inside is the physical path of something within a physical directory.
type Inside struct{ Directory, Relative string }

func (i Inside) Path() string { return filepath.Join(i.Directory, i.Relative) }

// ResolveInside is [ResolvePath] for a path that must not lead out of the
// directory, neither by its name nor through a link.
func ResolveInside(directory, path string) (Inside, error) {
	canonical, err := CanonicalPath(directory)
	if err != nil {
		return Inside{}, err
	}
	resolved, err := ResolvePath(canonical, path)
	if err != nil {
		return Inside{}, err
	}
	relative, inside := RelativeTo(canonical, resolved)
	if !inside {
		return Inside{}, fmt.Errorf("%w: %q", ErrOutside, path)
	}
	return Inside{Directory: canonical, Relative: relative}, nil
}

func canonicalPath(path string, linkParents *[]string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", ErrAbsolutePathRequired
	}
	resolved, directory, err := resolve(path, 0, linkParents)
	if err != nil {
		return "", &os.PathError{Op: resolveOperation, Path: path, Err: err}
	}
	// Resolve the directory spelling without choosing another name for a hard-linked file.
	spelling, err := directorySpelling(directory)
	if err != nil {
		return "", &os.PathError{Op: resolveOperation, Path: path, Err: err}
	}
	if spelling == directory {
		return resolved, nil
	}
	suffix, err := filepath.Rel(directory, resolved)
	if err != nil {
		return "", err
	}
	return filepath.Join(spelling, suffix), nil
}

// RelativeTo names a path from a directory that contains it. It compares the
// spellings alone, so a trust boundary has to pass canonical paths.
func RelativeTo(directory, path string) (string, bool) {
	relative, err := filepath.Rel(directory, path)
	return relative, err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func PathsOverlap(first, second string) (bool, error) {
	if !filepath.IsAbs(first) || !filepath.IsAbs(second) {
		return false, ErrAbsolutePathRequired
	}
	_, below := RelativeTo(first, second)
	_, above := RelativeTo(second, first)
	return below || above, nil
}

func resolve(abs string, depth int, linkParents *[]string) (resolved, directory string, err error) {
	if depth > MaxSymlinks {
		return "", "", syscall.ELOOP
	}
	abs = filepath.FromSlash(abs)
	volume := filepath.VolumeName(abs)
	separator := string(filepath.Separator)
	current := volume + separator
	directory = current
	info, err := os.Stat(current)
	if err != nil {
		return "", "", fmt.Errorf("inspect filesystem root %q: %w", current, err)
	}
	parts := strings.Split(abs[len(volume):], separator)
	for index, name := range parts {
		if info != nil && !info.IsDir() {
			return "", "", &os.PathError{Op: resolveOperation, Path: abs, Err: syscall.ENOTDIR}
		}
		switch name {
		case "", ".":
			continue
		case "..":
			parent := filepath.Dir(current)
			if current == directory {
				directory = parent
			}
			current = parent
			info = nil
			continue
		}
		candidate := filepath.Join(current, name)
		info, err = os.Lstat(candidate)
		if os.IsNotExist(err) {
			current = candidate
			info = nil
			continue
		}
		if err != nil {
			return "", "", fmt.Errorf("inspect filesystem path %q: %w", candidate, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			current = candidate
			if info.IsDir() {
				directory = candidate
			}
			continue
		}
		target, err := symlinkTarget(candidate, current, volume)
		if err != nil {
			return "", "", err
		}
		if linkParents != nil {
			parent, err := directorySpelling(current)
			if err != nil {
				return "", "", err
			}
			*linkParents = append(*linkParents, parent)
		}
		// A missing component can be canceled by .. and expose an existing
		// symlink later. Every remaining component still needs physical resolution.
		if remaining := parts[index+1:]; len(remaining) > 0 {
			target += separator + strings.Join(remaining, separator)
		}
		return resolve(target, depth+1, linkParents)
	}
	return current, directory, nil
}

func symlinkTarget(link, directory, volume string) (string, error) {
	target, err := os.Readlink(link)
	if err != nil {
		return "", fmt.Errorf("read symbolic link %q: %w", link, err)
	}
	target = filepath.FromSlash(target)
	switch {
	case filepath.IsAbs(target):
		return target, nil
	case filepath.VolumeName(target) != "":
		return "", fmt.Errorf("symbolic link %q has a volume-relative target", link)
	case len(target) > 0 && os.IsPathSeparator(target[0]):
		return volume + target, nil
	default:
		return directory + string(filepath.Separator) + target, nil
	}
}
