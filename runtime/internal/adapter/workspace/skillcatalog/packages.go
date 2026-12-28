package skillcatalog

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	skillspec "github.com/Tangerg/scope/skills"
)

type Bundle struct {
	Root       string
	Dependency plugin.Dependency
	Skills     []plugin.Skill
}
type Packages interface {
	Bundles(context.Context) ([]Bundle, error)
	// KeptBundles supplies exactly the named releases or fails.
	KeptBundles(context.Context, []plugin.Dependency) ([]Bundle, error)
	ReadResource(context.Context, plugin.Dependency, string, string) ([]byte, error)
}
type packageSkillSource struct {
	bundle    Bundle
	authority Packages
}

func (s *packageSkillSource) names(context.Context) ([]string, error) {
	names := make([]string, len(s.bundle.Skills))
	for i, item := range s.bundle.Skills {
		names[i] = item.Name
	}
	return names, nil
}

func (s *packageSkillSource) Lookup(ctx context.Context, name string) (skillspec.Summary, error) {
	if err := skillSourceContextError(ctx, skillSourceLookup); err != nil {
		return skillspec.Summary{}, err
	}
	index := slices.IndexFunc(s.bundle.Skills, func(skill plugin.Skill) bool { return skill.Name == name })
	if index < 0 {
		return skillspec.Summary{}, skillspec.ErrSkillNotFound
	}
	skill := s.bundle.Skills[index]
	return skillspec.Summary{Name: skill.Name, Description: skill.Description}, nil
}

func (s *packageSkillSource) document(ctx context.Context, name string) (*skillspec.Skill, []byte, error) {
	if err := skillSourceContextError(ctx, skillSourceLoad); err != nil {
		return nil, nil, err
	}
	content, err := s.authority.ReadResource(ctx, s.bundle.Dependency, name, skillspec.SkillFile)
	if cancelErr := skillSourceContextError(ctx, skillSourceLoad); cancelErr != nil {
		return nil, nil, errors.Join(err, cancelErr)
	}
	if err != nil {
		return nil, nil, err
	}
	skill, err := skilldocument.Load(ctx, name, content)
	return skill, content, err
}

func (s *packageSkillSource) OpenResource(ctx context.Context, name, resource string) (fs.File, error) {
	if err := skillSourceContextError(ctx, skillSourceOpenResource); err != nil {
		return nil, err
	}
	content, err := s.authority.ReadResource(ctx, s.bundle.Dependency, name, resource)
	if cancelErr := skillSourceContextError(ctx, skillSourceOpenResource); cancelErr != nil {
		return nil, errors.Join(err, cancelErr)
	}
	if err != nil {
		return nil, err
	}
	if len(content) > domainskills.MaxSkillResourceBytes {
		return nil, domainskills.ErrResourceTooLarge
	}
	return &skillResourceBytes{Reader: bytes.NewReader(content), name: resource}, nil
}

type skillResourceBytes struct {
	*bytes.Reader
	name string
}

func (f *skillResourceBytes) Close() error               { return nil }
func (f *skillResourceBytes) Stat() (fs.FileInfo, error) { return f, nil }
func (f *skillResourceBytes) Name() string               { return f.name }
func (f *skillResourceBytes) Size() int64                { return f.Reader.Size() }
func (f *skillResourceBytes) Mode() fs.FileMode          { return filesystem.ReadOnlyFileMode }
func (f *skillResourceBytes) ModTime() time.Time         { return time.Time{} }
func (f *skillResourceBytes) IsDir() bool                { return false }
func (f *skillResourceBytes) Sys() any                   { return nil }

func (s *packageSkillSource) documentPath(name string) string {
	return filepath.Join(s.bundle.Root, name, skillspec.SkillFile)
}
