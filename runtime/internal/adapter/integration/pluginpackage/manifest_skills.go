package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"

	"github.com/Tangerg/frame/sdk/go"
	skillspec "github.com/Tangerg/scope/skills"
)

// readSkills leaves out a Skill that is not valid, because the package standard
// has a client go on without it.
func readSkills(ctx context.Context, files packageFiles) (skills []plugin.Skill, omitted []plugin.OmittedSkill, err error) {
	if info, err := fs.Stat(files.FS, skillsDirectory); errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return nil, nil, nil
	}
	directory, err := fs.ReadDir(files.FS, skillsDirectory)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	for _, entry := range directory {
		if !entry.IsDir() {
			continue
		}
		skill, err := readSkill(ctx, files, entry.Name())
		switch {
		case err == nil:
			skills = append(skills, skill)
		case errors.Is(err, fs.ErrNotExist):
		case errors.Is(err, errUnreadable), frame.ContextError(ctx) != nil:
			return nil, nil, err
		default:
			reason := fault{error: err, category: skillspec.ErrInvalidSkill}
			omitted = append(omitted, plugin.OmittedSkill{Name: entry.Name(), Reason: reason.Error()})
		}
	}
	return skills, omitted, nil
}

func readSkill(ctx context.Context, files packageFiles, name string) (plugin.Skill, error) {
	content, err := files.read(ctx, path.Join(skillsDirectory, name, skillspec.SkillFile), domainskills.MaxAuthoredSkillDocumentBytes)
	if err != nil {
		return plugin.Skill{}, err
	}
	skill, err := skilldocument.Load(ctx, name, content)
	if err != nil {
		return plugin.Skill{}, err
	}
	return plugin.Skill{Name: skill.Name, Description: skill.Description}, nil
}
