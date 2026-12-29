package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/skill"

	"github.com/samber/lo"
)

var ErrSkillUnavailable = errors.New("workspace: skill is unavailable")

type SkillCatalog interface {
	// List reports one choice per visible name, with entries and diagnostics in name order.
	List(ctx context.Context, root session.Workspace) (SkillDiscovery, error)
	Get(ctx context.Context, root session.Workspace, id string) (SkillDetail, error)
}

type SkillCurator interface {
	Managed(ctx context.Context) ([]skills.Entry, error)
	Move(ctx context.Context, id, version string, to skills.Lifecycle, submission operation.WorkflowSubmission, encode func(skills.Entry) ([]byte, error)) error
	ResumeMove(ctx context.Context, receipt operation.ReplayClaim) error
	RecoverPendingMove(ctx context.Context) error
}

type skillProposals interface {
	SubmitProposal(ctx context.Context, location session.Workspace, proposal skills.Proposal) (skills.ProposalRef, error)
	// Reviews selects one status unless it is empty.
	Reviews(ctx context.Context, root session.Workspace, status skill.ReviewStatus) ([]SkillReview, error)
	Review(ctx context.Context, root session.Workspace, author plugin.BindingChoice, revision string) (SkillReview, error)
	Approve(ctx context.Context, root session.Workspace, review SkillReview) error
	Reject(ctx context.Context, review SkillReview) error
}

// SkillReview is a proposal as its provider keeps it. The command that proposed
// it is its Revision.
type SkillReview struct {
	Author   plugin.BindingChoice `json:"author"`
	Status   skill.ReviewStatus   `json:"status"`
	Revision string               `json:"revision"`
	Proposal skills.Proposal      `json:"proposal"`
}

func (r SkillReview) Ref() skills.ProposalRef {
	return skills.CommandRef(r.Proposal.Scope, r.Proposal.Name, r.Revision)
}

func (r SkillReview) Validate() error {
	switch r.Status {
	case skill.Open, skill.Approved, skill.Rejected:
	default:
		return fmt.Errorf("workspace: invalid Skill review status %q", r.Status)
	}
	return errors.Join(r.Author.Validate(), r.Ref().Validate(), r.Proposal.Validate())
}

type Skills struct {
	SkillCatalog
	SkillCurator
	skillProposals
}

func NewSkills(catalog SkillCatalog, curator SkillCurator, proposals skillProposals) (*Skills, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{name: "catalog", value: catalog},
		{name: "curator", value: curator},
		{name: "proposal store", value: proposals},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("workspace: skills %s is required", required.name)
		}
	}
	return &Skills{
		SkillCatalog: catalog, SkillCurator: curator, skillProposals: proposals,
	}, nil
}

func (s *Skills) SubmitProposal(ctx context.Context, location session.Workspace, proposal skills.Proposal) (skills.ProposalRef, error) {
	if err := proposal.Validate(); err != nil {
		return skills.ProposalRef{}, err
	}
	return s.skillProposals.SubmitProposal(ctx, location, proposal)
}

func (s *Skills) Reviews(ctx context.Context, root session.Workspace, status skill.ReviewStatus) ([]SkillReview, error) {
	reviews, err := s.skillProposals.Reviews(ctx, root, status)
	if err != nil {
		return nil, err
	}
	if open := lo.CountBy(reviews, func(r SkillReview) bool { return r.Status == skill.Open }); open > 2*plugin.MaxInstallations*skill.MaxPendingProposalsPerScope {
		return nil, fmt.Errorf("%w: review catalog contains %d pending proposals", skills.ErrProposalQueueFull, open)
	}
	slices.SortFunc(reviews, func(first, second SkillReview) int {
		return cmp.Or(
			cmp.Compare(string(first.Proposal.Scope), string(second.Proposal.Scope)),
			cmp.Compare(first.Proposal.Name, second.Proposal.Name),
			cmp.Compare(first.Revision, second.Revision),
		)
	})
	for index := 1; index < len(reviews); index++ {
		previous, current := reviews[index-1].Ref(), reviews[index].Ref()
		if current == previous {
			return nil, fmt.Errorf("workspace: skill proposal catalog repeats current slot %s/%s", current.Scope, current.Name)
		}
	}
	return reviews, nil
}
