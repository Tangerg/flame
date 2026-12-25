package pluginservices

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/flame/sdk/go/skill"

	frame "github.com/Tangerg/frame/sdk/go"
)

type skillPublisher interface {
	Library(context.Context, string, skills.Scope) (string, error)
	Admit(context.Context, string, skills.Proposal) error
	Publish(ctx context.Context, root string, proposal skills.Proposal, review string, admit func(context.Context, func(context.Context) error) error) error
}

// SkillGovernance reaches the reviews that skill providers own, and publishes
// what a person approved.
type SkillGovernance struct {
	calls    *CommandCalls
	files    skillPublisher
	contract *plugincontract.Capability
}

func NewSkillGovernance(calls *CommandCalls, files skillPublisher) (*SkillGovernance, error) {
	contract, err := skilllearning.Contract()
	if err != nil {
		return nil, err
	}
	if calls == nil || files == nil {
		return nil, errors.New("skill reviews: commands and publication are required")
	}
	return &SkillGovernance{calls: calls, files: files, contract: contract}, nil
}

func (s *SkillGovernance) libraryID(ctx context.Context, root string, scope skills.Scope) (string, error) {
	path, err := s.files.Library(ctx, root, scope)
	if err != nil {
		return "", err
	}
	return identity.DigestStrings("skill-library", string(scope), path).String(), nil
}

func (s *SkillGovernance) selected(ctx context.Context) (plugins.ContributionBinding, bool, error) {
	c := s.calls
	return plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, s.contract)
}

func (s *SkillGovernance) ProposalAvailable(ctx context.Context) (bool, error) {
	_, available, err := s.selected(ctx)
	return available, err
}

func (s *SkillGovernance) provider(ctx context.Context) (plugins.ContributionBinding, error) {
	binding, available, err := s.selected(ctx)
	if err == nil && !available {
		err = plugin.ErrUnavailable
	}
	return binding, err
}

// author finds the release that now serves the provider of a review. A review
// stays with its provider when the role moves to another one.
func (s *SkillGovernance) author(ctx context.Context, choice plugin.BindingChoice) (plugins.ContributionBinding, error) {
	c := s.calls
	resolved, err := plugins.ResolveChoice(ctx, c.framework, c.installations, s.contract, choice)
	switch {
	case err != nil:
		return plugins.ContributionBinding{}, err
	case resolved.Availability == plugin.Missing:
		return plugins.ContributionBinding{}, fmt.Errorf("%w: its provider was removed", skills.ErrProposalChanged)
	case resolved.Availability != plugin.Available:
		return plugins.ContributionBinding{}, plugin.ErrUnavailable
	}
	return resolved.Binding, nil
}

func (s *SkillGovernance) SubmitProposal(ctx context.Context, root string, p skills.Proposal) (skills.ProposalRef, error) {
	var zero skills.ProposalRef
	if err := p.Validate(); err != nil {
		return zero, err
	}
	propose, err := skilllearning.ProposeMethod()
	if err != nil {
		return zero, err
	}
	ctx = operation.Bind(ctx, propose.Method().Name(), operation.Identity(ctx))
	id := operation.Identity(ctx)
	// The library may have changed since a repeated command was sent.
	if _, err := s.calls.routing.Get(ctx, id); errors.Is(err, plugin.ErrNotFound) {
		if err := s.files.Admit(ctx, root, p); err != nil {
			return zero, err
		}
	}
	library, err := s.libraryID(ctx, root, p.Scope)
	if err != nil {
		return zero, err
	}
	draft := skilllearning.Draft{
		Library: library, Scope: skill.Scope(p.Scope), Skill: skilllearning.Skill{Name: p.Name, Description: p.Description, Instructions: p.Instructions},
		Origin: skill.ProposalOrigin(p.Origin), SourceSession: p.SourceSession, Previous: p.Previous,
	}
	ref, err := invokeResolvedCommand(ctx, s.calls, propose, draft, s.provider)
	if err != nil {
		return zero, reviewError(err)
	}
	if ref.Command != id {
		return zero, skills.ErrProposalChanged
	}
	s.changed()
	return skills.CommandRef(p.Scope, p.Name, id), nil
}

func (s *SkillGovernance) Reviews(ctx context.Context, root string, status skill.ReviewStatus) ([]workspace.SkillReview, error) {
	user, userErr := s.libraryID(ctx, root, skills.ScopeUser)
	repository, repositoryErr := s.libraryID(ctx, root, skills.ScopeRepository)
	if err := errors.Join(userErr, repositoryErr); err != nil {
		return nil, err
	}
	installed, err := s.calls.installations.List(ctx)
	if err != nil {
		return nil, err
	}
	var reviews []workspace.SkillReview
	for _, snapshot := range installed {
		for _, contribution := range snapshot.Selected.Declaration().Contributions {
			if contribution.Contract != s.contract.Identity() || !snapshot.Installation.ServerEnabled(contribution.Server) {
				continue
			}
			source, err := plugins.BindContribution(snapshot, contribution)
			if err != nil {
				return nil, err
			}
			listed, err := s.list(ctx, root, source, skilllearning.ReviewFilter{User: user, Repository: repository, Status: status})
			if err != nil {
				return nil, err
			}
			reviews = append(reviews, listed...)
		}
	}
	return reviews, nil
}

func (s *SkillGovernance) list(ctx context.Context, root string, source plugins.ContributionBinding, filter skilllearning.ReviewFilter) (_ []workspace.SkillReview, returned error) {
	method, err := skilllearning.ReviewsMethod()
	if err != nil {
		return nil, err
	}
	lease, err := borrowContribution(ctx, s.calls.backends, source)
	if err != nil {
		return nil, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	list, err := query(ctx, source, lease, method, filter)
	if err != nil {
		return nil, err
	}
	reviews := make([]workspace.SkillReview, 0, len(list.Reviews))
	for _, ref := range list.Reviews {
		review, err := s.read(ctx, root, source, lease, ref)
		if errors.Is(err, skills.ErrProposalChanged) || err == nil && filter.Status != "" && review.Status != filter.Status {
			// It was replaced or decided after the provider listed it.
			continue
		}
		if err != nil {
			return nil, err
		}
		reviews = append(reviews, review)
	}
	return reviews, nil
}

func (s *SkillGovernance) Review(ctx context.Context, root string, author plugin.BindingChoice, revision string) (_ workspace.SkillReview, returned error) {
	source, err := s.author(ctx, author)
	if err != nil {
		return workspace.SkillReview{}, err
	}
	lease, err := borrowContribution(ctx, s.calls.backends, source)
	if err != nil {
		return workspace.SkillReview{}, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	return s.read(ctx, root, source, lease, skilllearning.ReviewRef{Command: revision})
}

func (s *SkillGovernance) read(ctx context.Context, root string, source plugins.ContributionBinding, lease *backend.Lease, ref skilllearning.ReviewRef) (workspace.SkillReview, error) {
	method, err := skilllearning.ReviewMethod()
	if err != nil {
		return workspace.SkillReview{}, err
	}
	kept, err := query(ctx, source, lease, method, ref)
	if err != nil {
		return workspace.SkillReview{}, reviewError(err)
	}
	draft := kept.Draft
	library, err := s.libraryID(ctx, root, skills.Scope(draft.Scope))
	if err != nil {
		return workspace.SkillReview{}, err
	}
	if draft.Library != library {
		return workspace.SkillReview{}, fmt.Errorf("%w: another library", skills.ErrProposalChanged)
	}
	return workspace.SkillReview{Author: source.Choice(), Status: kept.Status, Revision: ref.Command, Proposal: skills.Proposal{
		Scope: skills.Scope(draft.Scope), Name: draft.Skill.Name, Description: draft.Skill.Description, Instructions: draft.Skill.Instructions,
		Origin: skills.ProposalOrigin(draft.Origin), SourceSession: draft.SourceSession, Previous: draft.Previous,
	}}, nil
}

func (s *SkillGovernance) Reject(ctx context.Context, target workspace.SkillReviewTarget) error {
	method, err := skilllearning.RejectMethod()
	if err != nil {
		return err
	}
	return s.decide(ctx, target.Review, method)
}

func (s *SkillGovernance) Approve(ctx context.Context, target workspace.SkillReviewTarget) error {
	method, err := skilllearning.ApproveMethod()
	if err != nil {
		return err
	}
	review := target.Review
	if err := s.decide(ctx, review, method); err != nil {
		return err
	}
	err = s.files.Publish(ctx, target.Root, review.Proposal, review.Revision, func(ctx context.Context, place func(context.Context) error) error {
		return s.calls.framework.Admission().Admit(ctx, func(ctx context.Context) error {
			if _, err := s.author(ctx, review.Author); err != nil {
				return err
			}
			return place(ctx)
		})
	})
	if err != nil && !errors.Is(err, skills.ErrPublicationRefused) {
		return errors.Join(skills.ErrPublicationUnconfirmed, err)
	}
	s.changed()
	return err
}

// decide records a person's decision with the provider of the review. A
// repeated call finds the decision that the first one recorded.
func (s *SkillGovernance) decide(ctx context.Context, review workspace.SkillReview, method frame.TypedMethod[skilllearning.ReviewRef, struct{}]) error {
	name := method.Method().Name()
	ctx = operation.Bind(ctx, name, operation.Identity(ctx))
	caller, err := operation.Capture(ctx, installationTarget(review.Author.Installation))
	if err != nil {
		return err
	}
	if _, managed := operation.ActorFrom(ctx); managed || caller.Origin != extension.Human {
		return plugin.ErrInvalid
	}
	route, err := installationCommand(name, skilllearning.ReviewRef{Command: review.Revision}, func(ctx context.Context) (plugins.ContributionBinding, error) {
		return s.author(ctx, review.Author)
	})
	if err != nil {
		return err
	}
	_, receipt, err := s.calls.settleCommand(ctx, route)
	if receipt.Phase == plugin.CommandSucceeded {
		s.changed()
		return nil
	}
	if err == nil {
		_, err = receipt.End.Result()
	}
	return reviewError(err)
}

func (s *SkillGovernance) changed() {
	s.calls.publish.Notify(invalidation.Notice{Resource: invalidation.Skills})
}

// reviewError tells a reader to look at the review again when its provider
// refused the decision, or ended without anyone learning what it decided.
func reviewError(err error) error {
	refusal, refused := frame.RefusalOf(err)
	if refused && refusal.Code == skilllearning.StaleReview || plugin.OutcomeLost(err) {
		return errors.Join(skills.ErrProposalChanged, err)
	}
	return err
}
