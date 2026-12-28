package skillauthoring

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

type LifecycleMove struct {
	Result           []byte
	Name             string
	Destination      skills.Lifecycle
	RootID           string
	DirectoryID      string
	DocumentRevision string
	Receipt          operation.ReplayClaim
}

type MoveJournal interface {
	Prepare(context.Context, LifecycleMove) error
	Pending(context.Context) (LifecycleMove, bool, error)
	Complete(context.Context, LifecycleMove, error) error
}

var errUserLifecycleRequired = errors.New("skillauthoring: lifecycle commands require the personal library")

func (s *Store) Move(ctx context.Context, entry skills.Entry, to skills.Lifecycle, submission operation.WorkflowSubmission, result []byte) error {
	name := entry.Name
	if s.moves == nil {
		return errUserLifecycleRequired
	}
	if err := skills.ValidateName(name); err != nil {
		return err
	}
	if err := to.Validate(); err != nil {
		return err
	}
	root, release, err := s.openWritableRoot(ctx, "move skill")
	if err != nil {
		return err
	}
	defer release()
	source, destination := movePaths(name, to)
	directory, revision, err := readMoveSource(ctx, root, name, source)
	if err != nil {
		return err
	}
	rootID, err := directoryid.OfRoot(root)
	if err != nil {
		return err
	}
	if rootID != entry.RootID || revision != entry.Revision || directory != entry.DirectoryID {
		return skills.ErrConflict
	}
	if err := requireVacantDirectory(root, destination); err != nil {
		return err
	}
	usage, err := readUsage(ctx, root)
	if err != nil {
		return err
	}
	move := LifecycleMove{
		RootID: rootID, Name: name, Destination: to, DirectoryID: directory, DocumentRevision: revision,
		Receipt: submission.Receipt, Result: result,
	}
	if err := s.moves.Prepare(ctx, move); err != nil {
		return err
	}
	refusal, err := s.completeMove(submission.Dispatch(), root, move, usage)
	return errors.Join(refusal, err)
}

func (s *Store) RecoverPendingMove(ctx context.Context) error {
	if s.moves == nil {
		return errUserLifecycleRequired
	}
	move, pending, err := s.moves.Pending(ctx)
	if err != nil || !pending {
		return err
	}
	return s.ResumeMove(ctx, move.Receipt)
}

func (s *Store) ResumeMove(ctx context.Context, receipt operation.ReplayClaim) error {
	if s.moves == nil {
		return errUserLifecycleRequired
	}
	root, release, err := s.openLeasedRoot(ctx, "recover skill move")
	if err != nil {
		return err
	}
	defer release()
	move, pending, err := s.moves.Pending(ctx)
	if err != nil || !pending || move.Receipt != receipt {
		return err
	}
	// A bundle can keep its directory identity when moved to a different library.
	rootID, err := directoryid.OfRoot(root)
	if err != nil {
		return errors.Join(operation.ErrOutcomePending, err)
	}
	if rootID != move.RootID {
		return s.moves.Complete(ctx, move, skills.ErrConflict)
	}
	usage, err := readUsage(ctx, root)
	if err != nil {
		return errors.Join(operation.ErrOutcomePending, err)
	}
	_, err = s.completeMove(ctx, root, move, usage)
	return err
}

func (s *Store) requireSettledMove(ctx context.Context) error {
	if s.moves == nil {
		return nil
	}
	_, pending, err := s.moves.Pending(ctx)
	if err != nil {
		return err
	}
	if pending {
		return operation.ErrInProgress
	}
	return nil
}

func movePaths(name string, to skills.Lifecycle) (string, string) {
	active, archived := name, archiveDir(name)
	if to == skills.Active {
		return archived, active
	}
	return active, archived
}

func readMoveSource(ctx context.Context, root *os.Root, name, source string) (string, string, error) {
	directory, err := moveDirectoryID(root, source)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("%w: %q", skills.ErrNotFound, name)
	}
	if err != nil {
		return "", "", err
	}
	content, found, err := readSkill(ctx, root, source)
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", "", fmt.Errorf("%w: %q", skills.ErrNotFound, name)
	}
	if err := validateSkill(ctx, name, content); err != nil {
		return "", "", err
	}
	return directory, digestDocument(content, true), nil
}

func (s *Store) completeMove(ctx context.Context, root *os.Root, move LifecycleMove, usage map[string]usageRecord) (refusal, pendingErr error) {
	source, destination := movePaths(move.Name, move.Destination)
	cause := move.apply(ctx, root, source, destination, usage)
	if cause != nil && !errors.Is(cause, skills.ErrNotFound) && !errors.Is(cause, skills.ErrConflict) {
		return nil, errors.Join(operation.ErrOutcomePending, cause)
	}
	if err := s.moves.Complete(ctx, move, cause); err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	return cause, nil
}

func (m LifecycleMove) apply(ctx context.Context, root *os.Root, source, destination string, usage map[string]usageRecord) error {
	current, err := moveDirectoryID(root, destination)
	if err == nil && current == m.DirectoryID {
		return m.finishArchive(ctx, root, usage)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, skills.ErrConflict) {
		return err
	}
	if sourceErr := m.verifySource(ctx, root, source); sourceErr != nil {
		return sourceErr
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %q", skills.ErrConflict, destination)
	}
	if err := root.MkdirAll(filepath.Dir(destination), filesystem.SharedDirectoryMode); err != nil {
		return err
	}
	// Give a restored Skill a fresh grace floor before making it discoverable.
	if m.Destination == skills.Active {
		if err := clearSkillUsage(ctx, root, usage, m.Name); err != nil {
			return err
		}
	}
	if err := root.Rename(source, destination); err != nil {
		return err
	}
	return m.finishArchive(ctx, root, usage)
}

func (m LifecycleMove) verifySource(ctx context.Context, root *os.Root, source string) error {
	directory, err := moveDirectoryID(root, source)
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, skills.ErrConflict) {
		return err
	}
	if directory != m.DirectoryID {
		return fmt.Errorf("%w: original directory for %q", skills.ErrNotFound, m.Name)
	}
	content, found, err := readSkill(ctx, root, source)
	if err != nil {
		return err
	}
	if digestDocument(content, found) != m.DocumentRevision {
		return fmt.Errorf("%w: original document for %q", skills.ErrNotFound, m.Name)
	}
	return nil
}

func (m LifecycleMove) finishArchive(ctx context.Context, root *os.Root, usage map[string]usageRecord) error {
	if m.Destination == skills.Archived {
		return clearSkillUsage(ctx, root, usage, m.Name)
	}
	return nil
}

func clearSkillUsage(ctx context.Context, root *os.Root, usage map[string]usageRecord, name string) error {
	if _, exists := usage[name]; !exists {
		return nil
	}
	delete(usage, name)
	return writeUsage(ctx, root, usage)
}

func archiveActive(root *os.Root, name string) error {
	active, archived := movePaths(name, skills.Archived)
	if err := requireVacantDirectory(root, archived); err != nil {
		return err
	}
	if err := root.MkdirAll(archivedSubdir, filesystem.SharedDirectoryMode); err != nil {
		return fmt.Errorf("skillauthoring: create archive area: %w", err)
	}
	if err := root.Rename(active, archived); err != nil {
		return fmt.Errorf("skillauthoring: archive %q: %w", name, err)
	}
	return nil
}

func requireVacantDirectory(root *os.Root, directory string) error {
	_, err := root.Lstat(directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%w: %q", skills.ErrConflict, directory)
}
