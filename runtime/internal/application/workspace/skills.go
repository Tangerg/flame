package workspace

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/skill"

	"github.com/samber/lo"
)

var ErrSkillUnavailable = errors.New("workspace: skill is unavailable")

type SkillCatalog interface {
	List(ctx context.Context, cwd string) (SkillDiscovery, error)
	Get(ctx context.Context, cwd, name string) (SkillDetail, error)
}

type SkillCurator interface {
	List(ctx context.Context) ([]skills.Entry, error)
	Move(ctx context.Context, entry skills.Entry, destination skills.Lifecycle, submission operation.WorkflowSubmission, result []byte) error
	ResumeMove(ctx context.Context, receipt operation.ReplayClaim) error
	RecoverPendingMove(ctx context.Context) error
}

type SkillProposals interface {
	SubmitProposal(ctx context.Context, repositoryRoot string, proposal skills.Proposal) (skills.ProposalRef, error)
	// Reviews selects one status unless it is empty.
	Reviews(ctx context.Context, repositoryRoot string, status skill.ReviewStatus) ([]SkillReview, error)
	Review(ctx context.Context, repositoryRoot string, author plugin.BindingChoice, revision string) (SkillReview, error)
	Approve(ctx context.Context, target SkillReviewTarget) error
	Reject(ctx context.Context, target SkillReviewTarget) error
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
	scope     *Scope
	catalog   SkillCatalog
	curator   SkillCurator
	proposals SkillProposals
}

func NewSkills(scope *Scope, catalog SkillCatalog, curator SkillCurator, proposals SkillProposals) (*Skills, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{name: "scope", value: scope},
		{name: "catalog", value: catalog},
		{name: "curator", value: curator},
		{name: "proposal store", value: proposals},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("workspace: skills %s is required", required.name)
		}
	}
	return &Skills{
		scope: scope, catalog: catalog, curator: curator, proposals: proposals,
	}, nil
}

func (s *Skills) List(ctx context.Context, cwd string) (SkillDiscovery, error) {
	root, err := s.scope.ResolveRoot(cwd)
	if err != nil {
		return SkillDiscovery{}, err
	}
	catalog, err := s.catalog.List(ctx, root)
	if err != nil {
		return SkillDiscovery{}, err
	}
	if err := catalog.Validate(); err != nil {
		return SkillDiscovery{}, err
	}
	slices.SortFunc(catalog.Skills, func(first, second SkillSummary) int {
		return cmp.Compare(first.Name, second.Name)
	})
	slices.SortFunc(catalog.Diagnostics, func(a, b SkillDiagnostic) int { return cmp.Compare(a.Name, b.Name) })
	return catalog, nil
}

func (s *Skills) Get(ctx context.Context, cwd, name string) (SkillDetail, error) {
	if err := skills.ValidateName(name); err != nil {
		return SkillDetail{}, err
	}
	root, err := s.scope.ResolveRoot(cwd)
	if err != nil {
		return SkillDetail{}, err
	}
	detail, err := s.catalog.Get(ctx, root, name)
	if err != nil {
		return SkillDetail{}, err
	}
	if err := validateSkillSummary(detail.SkillSummary); err != nil {
		return SkillDetail{}, err
	}
	revision, err := hex.DecodeString(detail.Revision)
	if err != nil || len(revision) != sha256.Size || detail.Name != name || strings.TrimSpace(detail.Path) == "" || !utf8.ValidString(detail.Instructions) || len(detail.Instructions) > skills.MaxAuthoredSkillDocumentBytes {
		return SkillDetail{}, fmt.Errorf("workspace: invalid Skill detail %q", name)
	}
	return detail, nil
}

func (s *Skills) Managed(ctx context.Context) ([]skills.Entry, error) {
	entries, err := s.curator.List(ctx)
	if err != nil {
		return nil, err
	}
	if len(entries) > skills.MaxSkillsPerSource {
		return nil, fmt.Errorf("%w: managed catalog contains %d Skills", skills.ErrLibraryCapacity, len(entries))
	}
	for index, entry := range entries {
		if err := entry.Validate(); err != nil {
			return nil, fmt.Errorf("workspace: managed Skill %d is invalid: %w", index+1, err)
		}
	}
	slices.SortFunc(entries, func(first, second skills.Entry) int {
		return cmp.Or(
			cmp.Compare(string(first.Lifecycle), string(second.Lifecycle)),
			cmp.Compare(first.Name, second.Name),
		)
	})
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if _, duplicate := seen[entry.Name]; duplicate {
			return nil, fmt.Errorf("workspace: managed Skill catalog repeats name %q", entry.Name)
		}
		seen[entry.Name] = struct{}{}
	}
	return entries, nil
}

func (s *Skills) Move(ctx context.Context, id, version string, destination skills.Lifecycle, submission operation.WorkflowSubmission, encode func(skills.Entry) ([]byte, error)) error {
	entries, err := s.Managed(ctx)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.ID() != id {
			continue
		}
		next, err := entry.Move(version, destination)
		if err != nil {
			return err
		}
		result, err := encode(next)
		if err != nil {
			return err
		}
		return s.curator.Move(ctx, entry, destination, submission, result)
	}
	return skills.ErrNotFound
}

func (s *Skills) ResumeMove(ctx context.Context, receipt operation.ReplayClaim) error {
	return s.curator.ResumeMove(ctx, receipt)
}

func (s *Skills) RecoverPendingMove(ctx context.Context) error {
	return s.curator.RecoverPendingMove(ctx)
}

func (s *Skills) SubmitProposal(ctx context.Context, cwd string, proposal skills.Proposal) (skills.ProposalRef, error) {
	if err := proposal.Validate(); err != nil {
		return skills.ProposalRef{}, err
	}
	root, err := s.scope.ResolveRoot(cwd)
	if err != nil {
		return skills.ProposalRef{}, err
	}
	return s.proposals.SubmitProposal(ctx, root, proposal)
}

func (s *Skills) Reviews(ctx context.Context, cwd string, status skill.ReviewStatus) ([]SkillReview, error) {
	root, err := s.scope.ResolveRoot(cwd)
	if err != nil {
		return nil, err
	}
	reviews, err := s.proposals.Reviews(ctx, root, status)
	if err != nil {
		return nil, err
	}
	if open := lo.CountBy(reviews, func(r SkillReview) bool { return r.Status == skill.Open }); open > 2*plugin.MaxInstallations*skill.MaxPendingProposalsPerScope {
		return nil, fmt.Errorf("%w: review catalog contains %d pending proposals", skills.ErrProposalQueueFull, open)
	}
	for index, review := range reviews {
		if err := review.Validate(); err != nil {
			return nil, fmt.Errorf("workspace: Skill proposal %d is invalid: %w", index+1, err)
		}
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

func validateSkillSummary(summary SkillSummary) error {
	if err := summary.Source.Validate(); err != nil {
		return err
	}
	return (skills.Entry{
		Name: summary.Name, Description: summary.Description, Lifecycle: skills.Active,
	}).Validate()
}

// SkillReviewTarget is a review as a person read it to decide on it. Nothing
// else may be published for that decision.
type SkillReviewTarget struct {
	Root   string      `json:"root"`
	Review SkillReview `json:"review"`
}

func (r SkillReviewTarget) Validate() error {
	if !filepath.IsAbs(r.Root) {
		return errors.New("workspace: a Skill review requires its resolved root")
	}
	return r.Review.Validate()
}

func (s *Skills) ReviewTarget(ctx context.Context, cwd string, author plugin.BindingChoice, revision string) (SkillReviewTarget, error) {
	root, err := s.scope.ResolveRoot(cwd)
	if err != nil {
		return SkillReviewTarget{}, err
	}
	review, err := s.proposals.Review(ctx, root, author, revision)
	if err != nil {
		return SkillReviewTarget{}, err
	}
	target := SkillReviewTarget{Root: root, Review: review}
	return target, target.Validate()
}

func (s *Skills) ApproveReview(ctx context.Context, target SkillReviewTarget) error {
	return s.proposals.Approve(ctx, target)
}

func (s *Skills) RejectReview(ctx context.Context, target SkillReviewTarget) error {
	return s.proposals.Reject(ctx, target)
}
