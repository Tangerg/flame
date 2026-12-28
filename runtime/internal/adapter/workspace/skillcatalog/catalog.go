package skillcatalog

import (
	"context"
	"errors"
	"fmt"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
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
		return nil, "", fmt.Errorf("%w: %w", skillspec.ErrInvalidSkill, err)
	}
	user, err := openRuntimeSkillSource(c.userDir, c.userDir)
	if err != nil {
		return nil, "", err
	}
	if user == nil {
		return nil, "", skillspec.ErrSkillNotFound
	}
	skill, content, err := user.document(ctx, name)
	if err != nil {
		return nil, "", err
	}
	return skill, skilldocument.Revision(content), nil
}

var _ workspaceapp.SkillCatalog = Catalog{}

func (c Catalog) List(ctx context.Context, cwd session.Workspace) (workspaceapp.SkillDiscovery, error) {
	selected, err := resolveSkills(ctx, cwd, c.userDir, c.sources, nil)
	if err != nil {
		return workspaceapp.SkillDiscovery{}, err
	}
	return selected.list(ctx)
}

func (c Catalog) Get(ctx context.Context, cwd session.Workspace, id string) (workspaceapp.SkillDetail, error) {
	selected, err := resolveSkills(ctx, cwd, c.userDir, c.sources, nil)
	if err != nil {
		return workspaceapp.SkillDetail{}, err
	}
	name, found := selected.lookupID(id)
	if !found {
		return workspaceapp.SkillDetail{}, domainskills.ErrNotFound
	}
	detail, err := selected.get(ctx, name)
	if cancelErr := skillSourceContextError(ctx, skillSourceInspect); cancelErr != nil {
		return workspaceapp.SkillDetail{}, errors.Join(err, cancelErr)
	}
	if errors.Is(err, skillspec.ErrSkillNotFound) || errors.Is(err, directoryid.ErrChanged) {
		return workspaceapp.SkillDetail{}, fmt.Errorf("%w: %w", domainskills.ErrNotFound, err)
	}
	if errors.Is(err, skillspec.ErrInvalidSkill) || errors.Is(err, domainskills.ErrDocumentTooLarge) {
		return workspaceapp.SkillDetail{}, fmt.Errorf("%w: %w", workspaceapp.ErrSkillUnavailable, err)
	}
	return detail, err
}
