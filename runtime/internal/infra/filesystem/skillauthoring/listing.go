package skillauthoring

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/repository"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	skillspec "github.com/Tangerg/scope/skills"
)

func (s *Store) List(ctx context.Context) ([]skills.Entry, error) {
	if err := contextError(ctx, "list managed skills"); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	root, cleanup, err := s.openLeasedRoot(ctx, "list managed skills")
	if err != nil {
		return nil, err
	}
	defer cleanup()
	activeNames, archivedNames, err := managedSkillNames(root)
	if err != nil {
		return nil, err
	}
	active, err := managedEntries(ctx, root, ".", activeNames, skills.Active)
	if err != nil {
		return nil, err
	}
	archived, err := managedEntries(ctx, root, archivedSubdir, archivedNames, skills.Archived)
	if err != nil {
		return nil, err
	}
	return append(active, archived...), nil
}

func managedEntries(ctx context.Context, root *os.Root, directory string, names []string, lifecycle skills.Lifecycle) ([]skills.Entry, error) {
	out := make([]skills.Entry, 0, len(names))
	if len(names) == 0 {
		return out, nil
	}
	rootID, err := repository.DirectoryID(root.Name())
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := contextError(ctx, "list managed skills"); err != nil {
			return nil, err
		}
		source := filepath.Join(directory, name)
		directoryID, err := moveDirectoryID(root, source)
		if err != nil {
			return nil, err
		}
		content, found, err := readSkill(root, source)
		if err != nil {
			return nil, fmt.Errorf("skillauthoring: list %s skill %q: %w", lifecycle, name, err)
		}
		if !found {
			continue
		}
		skill, err := skilldocument.Load(ctx, name, content)
		if errors.Is(err, skillspec.ErrInvalidSkill) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("skillauthoring: load %s skill %q: %w", lifecycle, name, err)
		}
		out = append(out, skills.Entry{RootID: rootID, DirectoryID: directoryID, Revision: digestDocument(content, true), Name: name, Description: skill.Description, Lifecycle: lifecycle})
	}
	return out, nil
}

func ensureManagedSkillCapacity(root *os.Root) error {
	active, archived, err := managedSkillNames(root)
	if err != nil {
		return err
	}
	if len(active)+len(archived) >= skills.MaxSkillsPerSource {
		return fmt.Errorf(
			"%w: scope already contains %d managed Skills",
			skills.ErrLibraryCapacity,
			len(active)+len(archived),
		)
	}
	return nil
}

func managedSkillNames(root *os.Root) ([]string, []string, error) {
	active, err := managedSkillNamesAt(root, ".")
	if err != nil {
		return nil, nil, err
	}
	archived, err := managedSkillNamesAt(root, archivedSubdir)
	if err != nil {
		return nil, nil, err
	}
	if len(active)+len(archived) > skills.MaxSkillsPerSource {
		return nil, nil, fmt.Errorf(
			"%w: scope contains %d active and archived Skills; limit is %d",
			skills.ErrLibraryCapacity,
			len(active)+len(archived),
			skills.MaxSkillsPerSource,
		)
	}
	return active, archived, nil
}

func managedSkillNamesAt(root *os.Root, path string) ([]string, error) {
	directory, _, err := filesystem.OpenDirectoryAt(root, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("skillauthoring: list managed skills at %q: %w", path, err)
	}
	entries, readErr := directory.ReadDir(skills.MaxSkillDirectoryEntries + 1)
	if errors.Is(readErr, io.EOF) {
		readErr = nil
	}
	closeErr := directory.Close()
	if readErr != nil || closeErr != nil {
		return nil, fmt.Errorf("skillauthoring: list managed skills at %q: %w", path, errors.Join(readErr, closeErr))
	}
	if len(entries) > skills.MaxSkillDirectoryEntries {
		return nil, fmt.Errorf(
			"%w: %q contains more than %d directory entries",
			skills.ErrLibraryCapacity,
			path,
			skills.MaxSkillDirectoryEntries,
		)
	}
	names := make([]string, 0, min(len(entries), skills.MaxSkillsPerSource))
	for _, entry := range entries {
		if !entry.IsDir() || !validName(entry.Name()) {
			continue
		}
		if len(names) == skills.MaxSkillsPerSource {
			return nil, fmt.Errorf(
				"%w: %q contains more than %d Skills",
				skills.ErrLibraryCapacity,
				path,
				skills.MaxSkillsPerSource,
			)
		}
		names = append(names, entry.Name())
	}
	return names, nil
}
