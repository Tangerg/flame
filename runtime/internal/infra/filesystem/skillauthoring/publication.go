package skillauthoring

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// Publish places the approved proposal of a review once, however often it is
// called. admit runs the placement under the authority that the review needs.
func (s *Store) Publish(ctx context.Context, proposal skills.Proposal, review, journal string, admit func(context.Context, func(context.Context) error) error) error {
	if admit == nil {
		return errors.New("skill publication: original authority is required")
	}
	if err := s.validatePublication(proposal); err != nil {
		return err
	}
	if err := skills.CommandRef(proposal.Scope, proposal.Name, review).Validate(); err != nil {
		return err
	}
	if !filepath.IsAbs(journal) {
		return errors.New("skill publication: private journal is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	root, release, err := s.openLeasedRoot(ctx, "publish approved bytes")
	if err != nil {
		return err
	}
	defer release()
	p := publication{store: s, root: root, proposal: proposal, review: review, admit: admit}
	return p.commit(ctx, journal)
}

type publication struct {
	store    *Store
	root     *os.Root
	proposal skills.Proposal
	review   string
	admit    func(context.Context, func(context.Context) error) error
}

func (p publication) binding() string {
	return identity.DigestStrings("skill-publication", p.store.root, p.proposal.Digest()).String()
}

func (p publication) commit(ctx context.Context, journal string) (err error) {
	if err := os.MkdirAll(journal, filesystem.PrivateDirectoryMode); err != nil {
		return err
	}
	root, err := os.OpenRoot(journal)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	receipt, binding := publicationReceipt{root: root, review: p.review}, p.binding()
	record, found, err := receipt.load(ctx)
	if err != nil {
		return err
	}
	if found && record.Binding != binding {
		return skills.ErrProposalChanged
	}
	switch record.State {
	case publicationPublished:
		p.cleanStage(ctx)
		return nil
	case publicationRefused:
		p.cleanStage(ctx)
		return skills.ErrPublicationRefused
	}
	if err := p.store.requireSettledMove(ctx); err != nil {
		return err
	}
	if !found {
		proof, err := p.prepare(ctx)
		if err != nil {
			return p.settle(ctx, receipt, binding, err)
		}
		record = publicationRecord{Binding: binding, State: publicationPrepared, Proof: &proof}
		if err := receipt.save(record); err != nil {
			return err
		}
	}
	placed, err := p.placed(*record.Proof)
	if err == nil && !placed {
		// The library lease precedes Frame's admission, as it does for a skill move.
		err = p.admit(ctx, func(ctx context.Context) error { return p.place(ctx, *record.Proof) })
	}
	return p.settle(ctx, receipt, binding, err)
}

func (p publication) settle(ctx context.Context, receipt publicationReceipt, binding string, cause error) error {
	state := publicationPublished
	if cause != nil {
		if !knownPublicationRefusal(cause) {
			return cause
		}
		state = publicationRefused
	}
	if err := receipt.save(publicationRecord{Binding: binding, State: state}); err != nil {
		return errors.Join(skills.ErrPublicationUnconfirmed, cause, err)
	}
	p.cleanStage(ctx)
	if state == publicationRefused {
		return errors.Join(skills.ErrPublicationRefused, cause)
	}
	return cause
}

func knownPublicationRefusal(err error) bool {
	return errors.Is(err, skills.ErrConflict) || errors.Is(err, skills.ErrProposalChanged) || errors.Is(err, skills.ErrLibraryCapacity)
}

func (p publication) cleanStage(ctx context.Context) {
	if err := p.root.RemoveAll(p.stagedDirectory()); err != nil {
		slog.ErrorContext(ctx, "skill publication: remove retired staging directory", slog.String("skill.name", p.proposal.Name), telemetry.Error(err))
	}
}
