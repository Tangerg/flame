package skillcatalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	skillspec "github.com/Tangerg/scope/skills"
)

type Catalog struct {
	userDir string
	sources Sources
}

func New(userDir string, sources Sources) (Catalog, error) {
	if err := sources.Validate(); err != nil {
		return Catalog{}, err
	}
	return Catalog{userDir: userDir, sources: sources}, nil
}

func (c Catalog) CurrentDocument(ctx context.Context, name string) (*skillspec.Skill, string, error) {
	if err := skillspec.ValidateName(name); err != nil {
		return nil, "", fmt.Errorf("%w: %w", skillspec.ErrInvalid, err)
	}
	user, err := openRuntimeSkillSource(c.userDir, c.userDir)
	if err != nil {
		return nil, "", err
	}
	if user == nil {
		return nil, "", skillspec.ErrNotFound
	}
	skill, content, err := user.document(ctx, name)
	if err != nil {
		return nil, "", err
	}
	return skill, skilldocument.Revision(content), nil
}

var _ workspace.SkillCatalog = Catalog{}

func (c Catalog) List(ctx context.Context, cwd session.Workspace) (workspace.SkillDiscovery, error) {
	selected, err := resolveSkills(ctx, cwd, c.userDir, c.sources, nil)
	if err != nil {
		return workspace.SkillDiscovery{}, err
	}
	return selected.list(ctx)
}

func (c Catalog) Get(ctx context.Context, cwd session.Workspace, id string) (workspace.SkillDetail, error) {
	selected, err := resolveSkills(ctx, cwd, c.userDir, c.sources, nil)
	if err != nil {
		return workspace.SkillDetail{}, err
	}
	name, found := selected.lookupID(id)
	if !found {
		return workspace.SkillDetail{}, skills.ErrNotFound
	}
	detail, err := selected.get(ctx, name)
	if cancelErr := skillSourceContextError(ctx, skillSourceInspect); cancelErr != nil {
		return workspace.SkillDetail{}, errors.Join(err, cancelErr)
	}
	if errors.Is(err, skillspec.ErrNotFound) || errors.Is(err, directoryid.ErrChanged) {
		return workspace.SkillDetail{}, fmt.Errorf("%w: %w", skills.ErrNotFound, err)
	}
	if errors.Is(err, skillspec.ErrInvalid) || errors.Is(err, skills.ErrDocumentTooLarge) {
		return workspace.SkillDetail{}, fmt.Errorf("%w: %w", workspace.ErrSkillUnavailable, err)
	}
	return detail, err
}
