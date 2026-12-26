package skillcatalog

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/frame/sdk/go"
	skillspec "github.com/Tangerg/scope/skills"
)

type Directory struct {
	root string
}

func NewDirectory(root, boundary string) (*Directory, error) {
	physical, err := filesystem.ResolveInside(boundary, root)
	if errors.Is(err, filesystem.ErrOutside) {
		return nil, fmt.Errorf("skillcatalog: root %q resolves outside %q: %w", root, boundary, workspaceapp.ErrPathOutsideRoot)
	}
	if err != nil {
		return nil, fmt.Errorf("skillcatalog: resolve root %q: %w", root, err)
	}
	return &Directory{root: physical.Path()}, nil
}

func (d *Directory) openRoot() (*os.Root, error) {
	volume := filepath.VolumeName(d.root)
	root, err := os.OpenRoot(volume + string(filepath.Separator))
	if err != nil {
		return nil, err
	}
	for part := range strings.SplitSeq(d.root[len(volume):], string(filepath.Separator)) {
		if part == "" {
			continue
		}
		next, openErr := openSkillDirectory(root, part)
		if err := errors.Join(openErr, root.Close()); err != nil {
			if next != nil {
				err = errors.Join(err, next.Close())
			}
			return nil, err
		}
		root = next
	}
	return root, nil
}

func openSkillDirectory(parent *os.Root, name string) (*os.Root, error) {
	before, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if before.Mode()&fs.ModeSymlink != 0 {
		return nil, fmt.Errorf("skillcatalog: directory %q was redirected: %w", name, workspaceapp.ErrPathOutsideRoot)
	}
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	after, err := child.Stat(".")
	if err != nil {
		return nil, errors.Join(err, child.Close())
	}
	if !os.SameFile(before, after) {
		return nil, errors.Join(filesystem.ErrChanged, child.Close())
	}
	return child, nil
}

func (d *Directory) openRepository(ctx context.Context, name string) (*skillspec.Repository, *os.Root, error) {
	if err := skillspec.ValidateName(name); err != nil {
		return nil, nil, err
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, nil, err
	}
	root, err := d.openRoot()
	if err != nil {
		if cancelErr := frame.ContextError(ctx); cancelErr != nil {
			return nil, nil, errors.Join(err, cancelErr)
		}
		if errors.Is(err, fs.ErrNotExist) {
			err = errors.Join(skillspec.ErrSkillNotFound, err)
		}
		return nil, nil, err
	}
	repository, err := skillspec.NewDirectoryRepository(root, skillspec.RepositoryConfig{})
	if err != nil {
		return nil, nil, errors.Join(err, root.Close())
	}
	return repository, root, nil
}

func (d *Directory) List(ctx context.Context) ([]skillspec.Summary, error) {
	entries, err := d.directoryEntries(ctx)
	if err != nil {
		return nil, err
	}
	return d.loadSummaries(ctx, skillCandidateNames(entries))
}

func skillCandidateNames(entries []fs.DirEntry) []string {
	names := make([]string, 0, min(len(entries), domainskills.MaxSkillsPerSource))
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !validRuntimeSkillName(name) {
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (d *Directory) loadSummaries(ctx context.Context, names []string) ([]skillspec.Summary, error) {
	summaries := make([]skillspec.Summary, 0, len(names))
	for _, name := range names {
		summary, valid, err := d.loadSummary(ctx, name)
		if err != nil {
			return nil, err
		}
		if !valid {
			continue
		}
		if len(summaries) == domainskills.MaxSkillsPerSource {
			return nil, fmt.Errorf(
				"%w: source %q contains more than %d valid Skills",
				domainskills.ErrLibraryCapacity,
				d.root,
				domainskills.MaxSkillsPerSource,
			)
		}
		summaries = append(summaries, summary)
	}
	return summaries, nil
}

func (d *Directory) loadSummary(ctx context.Context, name string) (skillspec.Summary, bool, error) {
	if err := skillSourceContextError(ctx, skillSourceList); err != nil {
		return skillspec.Summary{}, false, err
	}
	skill, err := d.Load(ctx, name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, skillspec.ErrInvalidSkill) {
		return skillspec.Summary{}, false, nil
	}
	if err != nil {
		return skillspec.Summary{}, false, fmt.Errorf("skillcatalog: list: %w", err)
	}
	return skill.Summary(), true, nil
}

func (d *Directory) Lookup(ctx context.Context, name string) (skillspec.Summary, error) {
	repository, root, err := d.openRepository(ctx, name)
	if err != nil {
		return skillspec.Summary{}, err
	}
	summary, lookupErr := repository.Lookup(ctx, name)
	if err := errors.Join(lookupErr, root.Close(), frame.ContextError(ctx)); err != nil {
		return skillspec.Summary{}, err
	}
	return summary, nil
}

func (d *Directory) Load(ctx context.Context, name string) (*skillspec.Skill, error) {
	skill, _, err := d.document(ctx, name)
	return skill, err
}

func (d *Directory) CurrentDocument(ctx context.Context, name string) (*skillspec.Skill, string, error) {
	skill, content, err := d.document(ctx, name)
	if err != nil {
		return nil, "", err
	}
	return skill, fmt.Sprintf("%x", sha256.Sum256(content)), nil
}

func (d *Directory) document(ctx context.Context, name string) (*skillspec.Skill, []byte, error) {
	if !validRuntimeSkillName(name) {
		return nil, nil, fmt.Errorf("%w %q: invalid name", skillspec.ErrInvalidSkill, name)
	}
	if err := skillSourceContextError(ctx, skillSourceLoad); err != nil {
		return nil, nil, err
	}
	content, err := d.readDocument(ctx, name)
	if errors.Is(err, fs.ErrNotExist) {
		_, lookupErr := d.Lookup(ctx, name)
		return nil, nil, errors.Join(err, lookupErr)
	}
	if err != nil {
		return nil, nil, err
	}
	skill, err := skilldocument.Load(ctx, name, content)
	return skill, content, err
}

func (d *Directory) readDocument(ctx context.Context, name string) (_ []byte, err error) {
	root, err := d.openRoot()
	if err != nil {
		return nil, fmt.Errorf("skillcatalog: open %q: %w", d.root, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	content, err := filesystem.In(root, filepath.Join(name, skillspec.SkillFile)).Read(ctx, domainskills.MaxAuthoredSkillDocumentBytes)
	switch {
	case errors.Is(err, filesystem.ErrNotRegular):
		return nil, fmt.Errorf("%w %q: %w", skillspec.ErrInvalidSkill, name, err)
	case errors.Is(err, filesystem.ErrFileTooLarge):
		return nil, fmt.Errorf("%w: %q: %w", domainskills.ErrDocumentTooLarge, name, err)
	case err != nil:
		return nil, fmt.Errorf("skillcatalog: read %q: %w", name, err)
	}
	return content, nil
}

func (d *Directory) OpenResource(ctx context.Context, name, resource string) (fs.File, error) {
	repository, root, err := d.openRepository(ctx, name)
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

func (d *Directory) directoryEntries(ctx context.Context) ([]fs.DirEntry, error) {
	if err := skillSourceContextError(ctx, skillSourceList); err != nil {
		return nil, err
	}
	root, err := d.openRoot()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("skillcatalog: open %q: %w", d.root, err)
	}
	entries, more, err := filesystem.In(root, ".").List(domainskills.MaxSkillDirectoryEntries)
	if err := errors.Join(err, root.Close()); err != nil {
		return nil, fmt.Errorf("skillcatalog: list %q: %w", d.root, err)
	}
	if more {
		return nil, fmt.Errorf(
			"%w: source %q contains more than %d directory entries",
			domainskills.ErrLibraryCapacity,
			d.root,
			domainskills.MaxSkillDirectoryEntries,
		)
	}
	if err := skillSourceContextError(ctx, skillSourceList); err != nil {
		return nil, err
	}
	return entries, nil
}

func validRuntimeSkillName(name string) bool {
	return skillspec.ValidateName(name) == nil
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

func (d *Directory) documentPath(name string) string {
	return filepath.Join(d.root, name, skillspec.SkillFile)
}
