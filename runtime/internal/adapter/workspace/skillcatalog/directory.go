package skillcatalog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/frame/sdk/go"
	skillspec "github.com/Tangerg/scope/skills"
)

type directory struct {
	root session.Workspace
}

func (d *directory) openRoot() (*os.Root, error) {
	root, err := directoryid.OpenRoot(d.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.Join(skillspec.ErrSkillNotFound, err)
	}
	return root, err
}

func (d *directory) openRepository(ctx context.Context) (*skillspec.Repository, *os.Root, error) {
	if err := frame.ContextError(ctx); err != nil {
		return nil, nil, err
	}
	root, err := d.openRoot()
	if err != nil {
		return nil, nil, err
	}
	repository, err := skillspec.NewDirectoryRepository(root, skillspec.RepositoryConfig{})
	if err != nil {
		return nil, nil, errors.Join(err, root.Close())
	}
	return repository, root, nil
}

func (d *directory) Lookup(ctx context.Context, name string) (skillspec.Summary, error) {
	repository, root, err := d.openRepository(ctx)
	if err != nil {
		return skillspec.Summary{}, err
	}
	summary, lookupErr := repository.Lookup(ctx, name)
	if err := errors.Join(lookupErr, root.Close(), frame.ContextError(ctx)); err != nil {
		return skillspec.Summary{}, err
	}
	return summary, nil
}

func (d *directory) document(ctx context.Context, name string) (*skillspec.Skill, []byte, error) {
	if err := skillSourceContextError(ctx, skillSourceLoad); err != nil {
		return nil, nil, err
	}
	content, err := d.readDocument(ctx, name)
	if err != nil {
		return nil, nil, err
	}
	skill, err := skilldocument.Load(ctx, name, content)
	return skill, content, err
}

func (d *directory) readDocument(ctx context.Context, name string) (_ []byte, err error) {
	root, err := d.openRoot()
	if err != nil {
		return nil, fmt.Errorf("skillcatalog: open %q: %w", d.root.Path(), err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	content, err := filesystem.In(root, filepath.Join(name, skillspec.SkillFile)).Read(ctx, domainskills.MaxAuthoredSkillDocumentBytes)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// A missing bundle and an existing bundle with no SKILL.md have different meanings.
		_, statErr := root.Stat(name)
		if errors.Is(statErr, fs.ErrNotExist) {
			return nil, errors.Join(skillspec.ErrSkillNotFound, err)
		}
		if statErr != nil {
			return nil, errors.Join(err, statErr)
		}
		fallthrough
	case errors.Is(err, filesystem.ErrNotRegular):
		return nil, fmt.Errorf("%w %q: %w", skillspec.ErrInvalidSkill, name, err)
	case errors.Is(err, filesystem.ErrFileTooLarge):
		return nil, fmt.Errorf("%w: %q: %w", domainskills.ErrDocumentTooLarge, name, err)
	case err != nil:
		return nil, fmt.Errorf("skillcatalog: read %q: %w", name, err)
	}
	return content, nil
}

func (d *directory) OpenResource(ctx context.Context, name, resource string) (fs.File, error) {
	repository, root, err := d.openRepository(ctx)
	if err != nil {
		return nil, err
	}
	file, openErr := repository.OpenResource(ctx, name, resource)
	if err := errors.Join(openErr, root.Close(), frame.ContextError(ctx)); err != nil {
		if file != nil {
			err = errors.Join(err, file.Close())
		}
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("skillcatalog: inspect resource %q/%q: %w", name, resource, err), file.Close())
	}
	if info.Size() > domainskills.MaxSkillResourceBytes {
		return nil, errors.Join(
			fmt.Errorf(
				"%w: resource %q/%q is %d bytes; limit is %d",
				domainskills.ErrResourceTooLarge,
				name,
				resource,
				info.Size(),
				domainskills.MaxSkillResourceBytes,
			),
			file.Close(),
		)
	}
	if err := skillSourceContextError(ctx, skillSourceOpenResource); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return &boundedSkillResource{File: file, ctx: ctx, name: name, resource: resource}, nil
}

func (d *directory) names(ctx context.Context) ([]string, error) {
	if err := skillSourceContextError(ctx, skillSourceList); err != nil {
		return nil, err
	}
	root, err := directoryid.OpenRoot(d.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("skillcatalog: open %q: %w", d.root.Path(), err)
	}
	entries, more, err := filesystem.In(root, ".").List(domainskills.MaxSkillDirectoryEntries)
	if err := errors.Join(err, root.Close()); err != nil {
		return nil, fmt.Errorf("skillcatalog: list %q: %w", d.root.Path(), err)
	}
	if more {
		return nil, fmt.Errorf(
			"%w: source %q contains more than %d directory entries",
			domainskills.ErrLibraryCapacity,
			d.root.Path(),
			domainskills.MaxSkillDirectoryEntries,
		)
	}
	if err := skillSourceContextError(ctx, skillSourceList); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && skillspec.ValidateName(entry.Name()) == nil {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

type skillSourceOperation string

const (
	skillSourceInspect      skillSourceOperation = "inspect"
	skillSourceList         skillSourceOperation = "list"
	skillSourceLoad         skillSourceOperation = "load"
	skillSourceLookup       skillSourceOperation = "lookup"
	skillSourceOpenResource skillSourceOperation = "open resource"
	skillSourceSelect       skillSourceOperation = "select"
)

func skillSourceContextError(ctx context.Context, operation skillSourceOperation) error {
	if err := frame.ContextError(ctx); err != nil {
		return fmt.Errorf("skillcatalog: %s: %w", operation, err)
	}
	return nil
}

type boundedSkillResource struct {
	fs.File
	ctx      context.Context
	name     string
	resource string
	read     int64
}

func (b *boundedSkillResource) Read(buffer []byte) (int, error) {
	if err := skillSourceContextError(b.ctx, "read resource"); err != nil {
		return 0, err
	}
	remaining := int64(domainskills.MaxSkillResourceBytes) - b.read
	if remaining < 0 {
		return 0, b.tooLarge()
	}
	limit := int64(len(buffer))
	if limit > remaining+1 {
		limit = remaining + 1
	}
	read, err := b.File.Read(buffer[:limit])
	b.read += int64(read)
	if int64(read) > remaining {
		read = int(remaining)
		err = errors.Join(err, b.tooLarge())
	}
	if cancelErr := skillSourceContextError(b.ctx, "read resource"); cancelErr != nil {
		err = errors.Join(err, cancelErr)
	}
	return read, err
}

func (b *boundedSkillResource) tooLarge() error {
	return fmt.Errorf(
		"%w: resource %q/%q exceeds %d bytes",
		domainskills.ErrResourceTooLarge,
		b.name,
		b.resource,
		domainskills.MaxSkillResourceBytes,
	)
}

func (d *directory) documentPath(name string) string {
	return filepath.Join(d.root.Path(), name, skillspec.SkillFile)
}
