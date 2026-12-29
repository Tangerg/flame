package workspace

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skillauthoring"
)

type SkillLibraries struct {
	user    *skillauthoring.Store
	journal string
}

func NewSkillLibraries(user *skillauthoring.Store, journal string) (*SkillLibraries, error) {
	if user == nil || !filepath.IsAbs(journal) {
		return nil, errors.New("workspace: user skill library is required")
	}
	return &SkillLibraries{user: user, journal: journal}, nil
}

func (l *SkillLibraries) Admit(ctx context.Context, root session.Workspace, proposal skills.Proposal) error {
	store, err := l.store(proposal.Scope, root)
	if err != nil {
		return err
	}
	return store.Admit(ctx, proposal)
}

func (l *SkillLibraries) Publish(ctx context.Context, root session.Workspace, proposal skills.Proposal, review string, admit func(context.Context, func(context.Context) error) error) error {
	store, err := l.store(proposal.Scope, root)
	if err != nil {
		return err
	}
	return store.Publish(ctx, proposal, review, l.journal, admit)
}

func (l *SkillLibraries) store(scope skills.Scope, root session.Workspace) (*skillauthoring.Store, error) {
	switch scope {
	case skills.ScopeUser:
		return l.user, nil
	case skills.ScopeRepository:
		return skillauthoring.NewRepositoryStore(root)
	default:
		return nil, errors.New("workspace skill libraries: invalid skill scope")
	}
}
