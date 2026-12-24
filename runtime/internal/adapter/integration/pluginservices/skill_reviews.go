package pluginservices

import (
	"context"
	"errors"
	"fmt"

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
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type skillPublisher interface {
	Library(context.Context, string, skills.Scope) (string, error)
	Preimage(context.Context, string, skills.Proposal) (string, error)
	Publish(context.Context, string, skills.Proposal, string, string, func(context.Context, func(context.Context) error) error) error
}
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

func (s *SkillGovernance) SubmitProposal(ctx context.Context, root string, p skills.Proposal) (skills.ProposalRef, error) {
	var zero skills.ProposalRef
	if err := p.Validate(); err != nil {
		return zero, err
	}
	method, err := skilllearning.ProposeMethod()
	if err != nil {
		return zero, err
	}
	ctx = operation.Bind(ctx, method.Method().Name(), operation.Identity(ctx))
	original := operation.Identity(ctx)
	draft := skilllearning.Draft{Scope: skill.Scope(p.Scope), Skill: skilllearning.Skill{Name: p.Name, Description: p.Description, Instructions: p.Instructions}, Origin: skill.ProposalOrigin(p.Origin), SourceSession: p.SourceSession, Revises: p.Revises}
	record, err := s.calls.routing.Captured(ctx, original, method.Method().Name())
	switch {
	case err == nil:
		var retained skilllearning.Draft
		if err := record.Input.Decode(&retained); err != nil {
			return zero, err
		}
		draft.Previous = retained.Previous
	case errors.Is(err, plugin.ErrNotFound):
		draft.Previous, err = s.files.Preimage(ctx, root, p)
		if err != nil {
			return zero, err
		}
	default:
		return zero, err
	}
	draft.Library, err = s.libraryID(ctx, root, p.Scope)
	if err != nil {
		return zero, err
	}
	_, err = invokeResolvedCommand(ctx, s.calls, method.Method().Name(), draft, func(ref skilllearning.ReviewRef) error {
		if ref.Command != original {
			return skills.ErrProposalChanged
		}
		return nil
	}, s.provider)
	if err != nil {
		return zero, reviewError(err)
	}
	s.changed()
	return skills.CommandRef(p.Scope, p.Name, original), nil
}

var errDifferentLibrary = fmt.Errorf("%w: another library", skills.ErrProposalChanged)

type reviewDocument struct {
	draft  skilllearning.Draft
	record plugin.CommandBinding
}

func (s *SkillGovernance) document(ctx context.Context, root, id string) (reviewDocument, error) {
	var doc reviewDocument
	original, err := s.calls.routing.Get(ctx, id)
	if errors.Is(err, plugin.ErrNotFound) {
		return doc, skills.ErrNotFound
	}
	if err != nil {
		return doc, err
	}
	doc.record = original.Snapshot()
	if doc.record.Contract != s.contract.Identity() {
		return doc, skills.ErrProposalChanged
	}
	source, err := s.calls.original(ctx, doc.record)
	if err != nil {
		return doc, err
	}
	doc.draft, err = s.retainedDraft(ctx, source, doc.record)
	if err != nil {
		return doc, err
	}
	p := doc.proposal()
	if err := p.Validate(); err != nil {
		return doc, err
	}
	library, err := s.libraryID(ctx, root, p.Scope)
	if err != nil {
		return doc, err
	}
	if doc.draft.Library != library {
		return doc, errDifferentLibrary
	}
	return doc, nil
}

func (s *SkillGovernance) retainedDraft(ctx context.Context, source plugins.ContributionBinding, record plugin.CommandBinding) (skilllearning.Draft, error) {
	var draft skilllearning.Draft
	propose, e1 := skilllearning.ProposeMethod()
	mine, e2 := skilllearning.MineMethod()
	if err := errors.Join(e1, e2); err != nil {
		return draft, err
	}
	switch record.Method {
	case propose.Method().Name():
		err := record.Input.Decode(&draft)
		return draft, err
	case mine.Method().Name():
		var run skilllearning.Run
		if err := record.Input.Decode(&run); err != nil {
			return draft, err
		}
		result, err := originalSkillReceipt[skilllearning.MineResult](ctx, s.calls, source, record)
		if err != nil {
			return draft, err
		}
		if result.Proposal == nil {
			return draft, skills.ErrProposalChanged
		}
		return result.Proposal.Draft(run), nil
	default:
		return draft, skills.ErrProposalChanged
	}
}

func (d reviewDocument) proposal() skills.Proposal {
	v := d.draft
	return skills.Proposal{Scope: skills.Scope(v.Scope), Name: v.Skill.Name, Description: v.Skill.Description, Instructions: v.Skill.Instructions, Origin: skills.ProposalOrigin(v.Origin), SourceSession: v.SourceSession, Revises: v.Revises}
}

func (d reviewDocument) review(status workspace.SkillReviewStatus) workspace.SkillReview {
	return workspace.SkillReview{Author: d.record.Choice(), Status: status, Revision: d.record.ID, Proposal: d.proposal()}
}

func (s *SkillGovernance) ListProposals(ctx context.Context, root string) ([]workspace.SkillReview, error) {
	all, err := s.calls.installations.List(ctx)
	if err != nil {
		return nil, err
	}
	var result []workspace.SkillReview
	for _, snapshot := range all {
		for _, contribution := range snapshot.Selected.Declaration().Contributions {
			if contribution.Contract != s.contract.Identity() || !snapshot.Installation.ServerEnabled(contribution.Server) {
				continue
			}
			source, err := plugins.BindContribution(snapshot, contribution)
			if err != nil {
				return nil, err
			}
			items, err := s.list(ctx, root, source)
			if err != nil {
				return nil, err
			}
			result = append(result, items...)
		}
	}
	decided, err := s.decided(ctx, root)
	if err != nil {
		return nil, err
	}
	open := result[:0]
	for _, entry := range result {
		if _, settled := decided[entry.Revision]; !settled {
			open = append(open, entry)
		}
	}
	for _, entry := range decided {
		open = append(open, entry)
	}
	return open, nil
}

func (s *SkillGovernance) list(ctx context.Context, root string, source plugins.ContributionBinding) (_ []workspace.SkillReview, returned error) {
	borrowed, err := borrowContribution(ctx, s.calls.backends, source)
	if err != nil {
		return nil, err
	}
	defer func() { returned = errors.Join(returned, borrowed.Close()) }()
	method, err := skilllearning.QueueMethod()
	if err != nil {
		return nil, err
	}
	user, err := s.libraryID(ctx, root, skills.ScopeUser)
	if err != nil {
		return nil, err
	}
	repository, err := s.libraryID(ctx, root, skills.ScopeRepository)
	if err != nil {
		return nil, err
	}
	result, err := query(ctx, source, borrowed, method, skilllearning.Libraries{User: user, Repository: repository})
	if err != nil {
		return nil, err
	}
	if len(result.Proposals) > 2*skill.MaxPendingProposalsPerScope {
		return nil, skills.ErrProposalQueueFull
	}
	items := make([]workspace.SkillReview, 0, len(result.Proposals))
	for _, ref := range result.Proposals {
		doc, err := s.document(ctx, root, ref.Command)
		if errors.Is(err, plugin.ErrUnavailable) || errors.Is(err, plugin.ErrCommandRetired) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if doc.record.Choice() != source.Choice() {
			return nil, skills.ErrProposalChanged
		}
		items = append(items, doc.review(workspace.SkillReviewOpen))
	}
	return items, nil
}

func (s *SkillGovernance) admitted(ctx context.Context, root string, ref skills.ProposalRef) (reviewDocument, error) {
	doc, err := s.document(ctx, root, ref.Revision)
	if err != nil {
		return doc, err
	}
	if p := doc.proposal(); skills.CommandRef(p.Scope, p.Name, doc.record.ID) != ref {
		return doc, skills.ErrProposalChanged
	}
	caller, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: doc.record.Provider.InstallationID.String()})
	if err != nil || caller.Origin != extension.Human {
		return doc, plugin.ErrInvalid
	}
	if _, managed := operation.ActorFrom(ctx); managed {
		return doc, plugin.ErrInvalid
	}
	return doc, nil
}

func bindReviewCommand(ctx context.Context, method string) context.Context {
	return operation.Bind(ctx, method, operation.Identity(ctx))
}

func reviewMutation[P, R any](ctx context.Context, s *SkillGovernance, doc reviewDocument, method frame.TypedMethod[P, R], input P) (R, error) {
	child := bindReviewCommand(ctx, method.Method().Name())
	reply, err := invokeResolvedCommand[P, R](child, s.calls, method.Method().Name(), input, nil, func(ctx context.Context) (plugins.ContributionBinding, error) {
		return s.calls.original(ctx, doc.record)
	})
	return reply.value, reviewError(err)
}

func (s *SkillGovernance) RejectProposal(ctx context.Context, root string, ref skills.ProposalRef) error {
	doc, err := s.admitted(ctx, root, ref)
	if err != nil {
		return err
	}
	method, err := skilllearning.RejectMethod()
	if err != nil {
		return err
	}
	_, err = reviewMutation(ctx, s, doc, method, skilllearning.ReviewRef{Command: ref.Revision})
	if err == nil {
		s.changed()
	}
	return err
}

func (s *SkillGovernance) ApproveProposal(ctx context.Context, root string, ref skills.ProposalRef) error {
	doc, err := s.admitted(ctx, root, ref)
	if err != nil {
		return err
	}
	approve, approvalErr := skilllearning.ApproveMethod()
	confirm, confirmationErr := skilllearning.ConfirmMethod()
	if err := errors.Join(approvalErr, confirmationErr); err != nil {
		return err
	}
	reference := skilllearning.ReviewRef{Command: ref.Revision}
	if found, err := s.recoverReviewConfirmation(ctx, doc, confirm, approve.Method().Name(), reference); found || err != nil {
		return err
	}
	permit, err := reviewMutation(ctx, s, doc, approve, reference)
	if err != nil {
		return err
	}
	record, err := s.readReviewApproval(ctx, doc, approve.Method().Name(), reference, permit)
	if err != nil {
		return err
	}
	publishErr := s.publishApproved(ctx, root, doc, record, permit.Decision)
	if publishErr != nil && !errors.Is(publishErr, skills.ErrPublicationRefused) {
		return errors.Join(skills.ErrPublicationUnconfirmed, publishErr)
	}
	input := skilllearning.Publication{Proposal: reference, Permit: permit, Published: publishErr == nil}
	err = s.confirmReview(ctx, doc, confirm, input)
	return errors.Join(publishErr, err)
}

func (s *SkillGovernance) recoverReviewConfirmation(ctx context.Context, doc reviewDocument, method frame.TypedMethod[skilllearning.Publication, struct{}], approvalMethod string, reference skilllearning.ReviewRef) (bool, error) {
	child := bindReviewCommand(ctx, method.Method().Name())
	record, err := s.calls.routing.Captured(child, operation.Identity(child), method.Method().Name())
	if errors.Is(err, plugin.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var input skilllearning.Publication
	if err := record.Input.Decode(&input); err != nil {
		return true, err
	}
	if !doc.ownsReview(record, method.Method().Name()) || input.Proposal != reference {
		return true, frame.ErrConflict
	}
	if _, err := s.readReviewApproval(ctx, doc, approvalMethod, reference, input.Permit); err != nil {
		return true, err
	}
	return true, s.confirmReview(ctx, doc, method, input)
}

func (s *SkillGovernance) confirmReview(ctx context.Context, doc reviewDocument, method frame.TypedMethod[skilllearning.Publication, struct{}], input skilllearning.Publication) error {
	if _, err := reviewMutation(ctx, s, doc, method, input); err != nil {
		if errors.Is(err, plugin.ErrUnavailable) || errors.Is(err, plugin.ErrDisabled) || errors.Is(err, plugin.ErrStale) {
			return errors.Join(plugin.ErrCommandUnconfirmed, err)
		}
		return err
	}
	s.changed()
	if !input.Published {
		return skills.ErrPublicationRefused
	}
	return nil
}

func (d reviewDocument) ownsReview(record plugin.CommandBinding, method string) bool {
	return record.Method == method && record.Choice() == d.record.Choice() && record.Invocation.Origin == extension.Human
}

func (s *SkillGovernance) readReviewApproval(ctx context.Context, doc reviewDocument, method string, reference skilllearning.ReviewRef, permit skilllearning.Permit) (plugin.CommandBinding, error) {
	command, err := s.calls.routing.Get(ctx, permit.Decision)
	if err != nil {
		return plugin.CommandBinding{}, err
	}
	record := command.Snapshot()
	var original skilllearning.ReviewRef
	if err := record.Input.Decode(&original); err != nil {
		return plugin.CommandBinding{}, err
	}
	if !doc.ownsReview(record, method) || original != reference {
		return plugin.CommandBinding{}, skills.ErrProposalChanged
	}
	return record, nil
}

func (s *SkillGovernance) publishApproved(ctx context.Context, root string, doc reviewDocument, approval plugin.CommandBinding, decision string) error {
	return s.files.Publish(ctx, root, doc.proposal(), doc.draft.Previous, decision, func(ctx context.Context, publish func(context.Context) error) error {
		return s.calls.framework.Admission().Admit(ctx, func(ctx context.Context) error {
			if _, err := s.calls.original(ctx, approval); err != nil {
				return err
			}
			return publish(ctx)
		})
	})
}

func (s *SkillGovernance) changed() {
	s.calls.publish.Notify(invalidation.Notice{Resource: invalidation.Skills})
}

func reviewError(err error) error {
	if refusal, ok := frame.RefusalOf(err); ok && refusal.Code == skilllearning.StaleReview {
		return errors.Join(skills.ErrProposalChanged, err)
	}
	return err
}

// The provider owns the open queue. Confirmed review commands outlive those slots,
// including approvals whose separate file publication failed.
func (s *SkillGovernance) decided(ctx context.Context, root string) (map[string]workspace.SkillReview, error) {
	approve, e1 := skilllearning.ApproveMethod()
	reject, e2 := skilllearning.RejectMethod()
	if err := errors.Join(e1, e2); err != nil {
		return nil, err
	}
	result := map[string]workspace.SkillReview{}
	for _, action := range []struct {
		method string
		status workspace.SkillReviewStatus
	}{
		{approve.Method().Name(), workspace.SkillReviewApproved}, {reject.Method().Name(), workspace.SkillReviewRejected},
	} {
		commands, err := s.calls.routing.Succeeded(ctx, action.method)
		if err != nil {
			return nil, err
		}
		for _, record := range commands {
			if record.Contract != s.contract.Identity() {
				continue
			}
			var reference skilllearning.ReviewRef
			if err := record.Input.Decode(&reference); err != nil {
				return nil, err
			}
			doc, err := s.document(ctx, root, reference.Command)
			if errors.Is(err, errDifferentLibrary) || errors.Is(err, plugin.ErrUnavailable) || errors.Is(err, plugin.ErrCommandRetired) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !doc.ownsReview(record, action.method) {
				return nil, skills.ErrProposalChanged
			}
			if prev, ok := result[reference.Command]; ok && prev.Status != action.status {
				return nil, skills.ErrConflict
			}
			result[reference.Command] = doc.review(action.status)
		}
	}
	return result, nil
}
