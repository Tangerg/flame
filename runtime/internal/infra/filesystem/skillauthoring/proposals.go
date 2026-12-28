package skillauthoring

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
)

func digestDocument(content []byte, exists bool) string {
	if !exists {
		return ""
	}
	return skilldocument.Revision(content)
}

// Admit refuses a proposal that was not written against the current document.
func (s *Store) Admit(ctx context.Context, proposal skills.Proposal) error {
	if err := s.validatePublication(proposal); err != nil {
		return err
	}
	root, release, err := s.openLeasedRoot(ctx, "inspect publication target")
	if err != nil {
		return err
	}
	defer release()
	content, exists, err := readSkill(ctx, root, proposal.Name)
	if err != nil {
		return err
	}
	switch {
	case digestDocument(content, exists) == proposal.Previous:
		return nil
	case proposal.Revises():
		return skills.ErrProposalChanged
	default:
		return skills.ErrConflict
	}
}

func (s *Store) validatePublication(p skills.Proposal) error {
	scope := skills.ScopeUser
	if !s.repository.Empty() {
		scope = skills.ScopeRepository
	}
	if p.Scope != scope {
		return skills.ErrConflict
	}
	return p.Validate()
}
