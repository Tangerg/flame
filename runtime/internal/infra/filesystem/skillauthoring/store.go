package skillauthoring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	skillspec "github.com/Tangerg/scope/skills"
)

type Store struct {
	userRoot   string
	moves      MoveJournal
	repository session.Workspace
}

func NewUserStore(root string, moves MoveJournal) (*Store, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("skillauthoring: skills root must be absolute")
	}
	if moves == nil {
		return nil, errors.New("skillauthoring: user library requires a move journal")
	}
	return &Store{userRoot: root, moves: moves}, nil
}

func NewRepositoryStore(repository session.Workspace) (*Store, error) {
	if repository.Empty() {
		return nil, errors.New("skillauthoring: project library requires a workspace")
	}
	return &Store{repository: repository}, nil
}

func (s *Store) Library() string {
	if s.repository.Empty() {
		return s.userRoot
	}
	return skilldocument.RepositoryDirectory(s.repository.Path())
}

func (s *Store) ArchiveLibrary() string { return filepath.Join(s.Library(), archivedSubdir) }

func (s *Store) openRoot() (*os.Root, error) {
	if !s.repository.Empty() {
		parent, err := directoryid.OpenRoot(s.repository)
		if err != nil {
			return nil, err
		}
		defer parent.Close()
		relative := skilldocument.RepositoryDirectory(".")
		if err := parent.MkdirAll(relative, filesystem.SharedDirectoryMode); err != nil {
			return nil, err
		}
		return parent.OpenRoot(relative)
	}
	if err := os.MkdirAll(s.userRoot, filesystem.SharedDirectoryMode); err != nil {
		return nil, fmt.Errorf("skillauthoring: create skills root: %w", err)
	}
	root, err := os.OpenRoot(s.userRoot)
	if err != nil {
		return nil, fmt.Errorf("skillauthoring: open skills root: %w", err)
	}
	return root, nil
}

// The directory lease serializes library operations across stores and
// processes. Waiting for it must remain interruptible.
func (s *Store) openLeasedRoot(ctx context.Context, operation string) (*os.Root, func(), error) {
	root, err := s.openRoot()
	if err != nil {
		return nil, nil, err
	}
	lease, err := s.lease(ctx, root)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("skillauthoring: %s: acquire library lease: %w", operation, err), root.Close())
	}
	cleanup := func() {
		if err := errors.Join(lease.Release(), root.Close()); err != nil {
			slog.ErrorContext(ctx, "skillauthoring: release library lease",
				slog.Any("operation", operation), telemetry.Error(err))
		}
	}
	return root, cleanup, nil
}

func (s *Store) lease(ctx context.Context, root *os.Root) (*filesystem.Lease, error) {
	found, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	lease, err := filesystem.At(s.Library()).Expect(found).Lease(ctx)
	if errors.Is(err, filesystem.ErrChanged) {
		return nil, fmt.Errorf("%w: %w", skills.ErrConflict, err)
	}
	return lease, err
}

func (s *Store) openWritableRoot(ctx context.Context, operation string) (*os.Root, func(), error) {
	root, release, err := s.openLeasedRoot(ctx, operation)
	if err != nil {
		return nil, nil, err
	}
	// Other writers must leave the original directory and its activity intact
	// until the interrupted move's receipt is settled.
	if err := s.requireSettledMove(ctx); err != nil {
		release()
		return nil, nil, err
	}
	return root, release, nil
}

func archiveDir(name string) string {
	return filepath.Join(archivedSubdir, name)
}

func validateSkill(ctx context.Context, name string, content []byte) error {
	skill, err := skilldocument.Load(ctx, name, content)
	if err != nil {
		return fmt.Errorf("skillauthoring: load skill %q: %w", name, err)
	}
	if strings.TrimSpace(skill.Instructions) == "" {
		return fmt.Errorf("skillauthoring: validate skill %q: skill instructions are required", name)
	}
	proposal := skills.Proposal{Name: skill.Name, Description: skill.Description, Instructions: skill.Instructions}
	return proposal.CheckSafety()
}

func contextError(ctx context.Context, operation string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("skillauthoring: %s: %w", operation, err)
	}
	return nil
}

func validName(name string) bool {
	return skillspec.ValidateName(name) == nil
}
