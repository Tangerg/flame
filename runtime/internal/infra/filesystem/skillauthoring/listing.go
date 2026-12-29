package skillauthoring

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	skillspec "github.com/Tangerg/scope/skills"
)

func (s *Store) Managed(ctx context.Context) ([]skills.Entry, error) {
	root, cleanup, err := s.openLeasedRoot(ctx, "list managed skills")
	if err != nil {
		return nil, err
	}
	defer cleanup()
	slots, err := managedSlots(root)
	if err != nil {
		return nil, err
	}
	entries := make([]skills.Entry, 0, len(slots))
	seen := make(map[string]bool, len(slots))
	for _, slot := range slots {
		entry, _, err := readEntry(ctx, root, slot)
		if errors.Is(err, skills.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if seen[entry.Name] {
			return nil, fmt.Errorf("skillauthoring: active and archived libraries both contain %q", entry.Name)
		}
		seen[entry.Name] = true
		entries = append(entries, entry)
	}
	return entries, nil
}

// Listing and moves use the same slots. A move must not open unrelated documents.
func managedSlots(root *os.Root) ([]skills.Slot, error) {
	active, archived, err := managedSkillNames(root)
	if err != nil {
		return nil, err
	}
	rootID, err := directoryid.OfRoot(root)
	if err != nil {
		return nil, err
	}
	slots := make([]skills.Slot, 0, len(active)+len(archived))
	add := func(names []string, state skills.Lifecycle) {
		for _, name := range names {
			slots = append(slots, skills.Slot{RootID: rootID, Name: name, Lifecycle: state})
		}
	}
	add(active, skills.Active)
	add(archived, skills.Archived)
	return slots, nil
}

func readEntry(ctx context.Context, root *os.Root, slot skills.Slot) (skills.Entry, string, error) {
	dir := slot.Name
	if slot.Lifecycle == skills.Archived {
		dir = archiveDir(slot.Name)
	}
	directory, err := moveDirectoryID(root, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return skills.Entry{}, "", errors.Join(skills.ErrNotFound, err)
	}
	if err != nil {
		return skills.Entry{}, "", err
	}
	content, found, err := readSkill(ctx, root, dir)
	if err != nil {
		return skills.Entry{}, "", err
	}
	if !found {
		return skills.Entry{}, "", skills.ErrNotFound
	}
	doc, err := skilldocument.Load(ctx, slot.Name, content)
	if errors.Is(err, skillspec.ErrInvalid) {
		return skills.Entry{}, "", errors.Join(skills.ErrNotFound, err)
	}
	if err != nil {
		return skills.Entry{}, "", fmt.Errorf("skillauthoring: load %s skill %q: %w", slot.Lifecycle, slot.Name, err)
	}
	entry := skills.Entry{Slot: slot, DirectoryID: directory, Revision: skilldocument.Revision(content), Description: doc.Description}
	return entry, doc.Instructions, nil
}

func ensureManagedSkillCapacity(root *os.Root) error {
	active, archived, err := managedSkillNames(root)
	if err != nil {
		return err
	}
	if len(active)+len(archived) >= skills.MaxSkillsPerSource {
		return fmt.Errorf(
			"%w: scope already contains %d managed skills",
			skills.ErrLibraryCapacity,
			len(active)+len(archived),
		)
	}
	return nil
}

func managedSkillNames(root *os.Root) (active, archived []string, err error) {
	active, err = managedSkillNamesAt(root, ".")
	if err != nil {
		return nil, nil, err
	}
	archived, err = managedSkillNamesAt(root, archivedSubdir)
	if err != nil {
		return nil, nil, err
	}
	if len(active)+len(archived) > skills.MaxSkillsPerSource {
		return nil, nil, fmt.Errorf(
			"%w: scope contains %d active and archived skills; limit is %d",
			skills.ErrLibraryCapacity,
			len(active)+len(archived),
			skills.MaxSkillsPerSource,
		)
	}
	return active, archived, nil
}

func managedSkillNamesAt(root *os.Root, path string) ([]string, error) {
	entries, more, err := filesystem.In(root, path).List(skills.MaxSkillDirectoryEntries)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("skillauthoring: list managed skills at %q: %w", path, err)
	}
	if more {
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
				"%w: %q contains more than %d skills",
				skills.ErrLibraryCapacity,
				path,
				skills.MaxSkillsPerSource,
			)
		}
		names = append(names, entry.Name())
	}
	return names, nil
}
