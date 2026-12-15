package skilldocument

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/frame/sdk/go"
	skillspec "github.com/Tangerg/scope/skills"
)

func Load(ctx context.Context, name string, content []byte) (*skillspec.Skill, error) {
	if len(content) > skills.MaxAuthoredSkillDocumentBytes {
		return nil, fmt.Errorf("%w: %q exceeds %d bytes", skills.ErrDocumentTooLarge, name, skills.MaxAuthoredSkillDocumentBytes)
	}
	if !utf8.Valid(content) {
		return nil, fmt.Errorf("%w %q: document is not UTF-8", skillspec.ErrInvalidSkill, name)
	}
	if err := skillspec.ValidateName(name); err != nil {
		return nil, err
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, fmt.Errorf("load skill %q: %w", name, err)
	}
	skill, err := skillspec.Parse(content)
	if canceled := frame.ContextError(ctx); canceled != nil {
		return nil, fmt.Errorf("load skill %q: %w", name, canceled)
	}
	if err != nil {
		return nil, fmt.Errorf("%w %q: %w", skillspec.ErrInvalidSkill, name, err)
	}
	if err := skill.ValidateFor(name); err != nil {
		return nil, err
	}
	return skill, nil
}
