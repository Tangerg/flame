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
	"github.com/Tangerg/flame/sdk/go/extension"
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
	Move(ctx context.Context, entry skills.Entry, destination skills.Lifecycle, submission operation.WorkflowSubmission, result []byte, validateProvider func(context.Context) error) error
	ResumeMove(ctx context.Context, receipt operation.ReplayClaim) error
	RecoverPendingMove(ctx context.Context) error
}

type SkillProposals interface {
	LibraryProvider(context.Context) (extension.ContributionSource, error)
	SubmitProposal(ctx context.Context, repositoryRoot string, proposal skills.Proposal) (skills.ProposalRef, error)
	ListProposals(ctx context.Context, repositoryRoot string) ([]skills.ProposalReview, error)
	ApproveProposal(ctx context.Context, repositoryRoot string, ref skills.ProposalRef) error
	RejectProposal(ctx context.Context, repositoryRoot string, ref skills.ProposalRef) error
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

func (s *Skills) LibraryProvider(ctx context.Context) (extension.ContributionSource, error) {
	return s.proposals.LibraryProvider(ctx)
}
func (s *Skills) Move(ctx context.Context, provider extension.ContributionSource, entry skills.Entry, destination skills.Lifecycle, submission operation.WorkflowSubmission, result []byte) error {
	return s.curator.Move(ctx, entry, destination, submission, result, func(tx context.Context) error {
		current, err := s.proposals.LibraryProvider(tx)
		if err != nil {
			return err
		}
		if current != provider {
			return plugin.ErrStale
		}
		return nil
	})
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

func (s *Skills) Proposals(ctx context.Context, cwd string) ([]skills.ProposalReview, error) {
	root, err := s.scope.ResolveRoot(cwd)
	if err != nil {
		return nil, err
	}
	proposals, err := s.proposals.ListProposals(ctx, root)
	if err != nil {
		return nil, err
	}
	if open := lo.CountBy(proposals, func(p skills.ProposalReview) bool { return p.Status == skills.ReviewOpen }); open > 2*plugin.MaxInstallations*skill.MaxPendingProposalsPerScope {
		return nil, fmt.Errorf("%w: review catalog contains %d pending proposals", skills.ErrProposalQueueFull, open)
	}
	for index, proposal := range proposals {
		if err := proposal.Validate(); err != nil {
			return nil, fmt.Errorf("workspace: Skill proposal %d is invalid: %w", index+1, err)
		}
	}
	slices.SortFunc(proposals, func(first, second skills.ProposalReview) int {
		return cmp.Or(
			cmp.Compare(string(first.Ref.Scope), string(second.Ref.Scope)),
			cmp.Compare(first.Ref.Name, second.Ref.Name),
			cmp.Compare(first.Ref.Revision, second.Ref.Revision),
		)
	})
	for index := 1; index < len(proposals); index++ {
		previous, current := proposals[index-1].Ref, proposals[index].Ref
		if current == previous {
			return nil, fmt.Errorf("workspace: skill proposal catalog repeats current slot %s/%s", current.Scope, current.Name)
		}
	}
	return proposals, nil
}

func validateSkillSummary(summary SkillSummary) error {
	if err := summary.Source.Validate(); err != nil {
		return err
	}
	return (skills.Entry{
		Name: summary.Name, Description: summary.Description, Lifecycle: skills.Active,
	}).Validate()
}

type SkillReviewTarget struct {
	Root     string             `json:"root"`
	Proposal skills.ProposalRef `json:"proposal"`
}

func (r SkillReviewTarget) Validate() error {
	if !filepath.IsAbs(r.Root) {
		return errors.New("workspace: a Skill review requires its resolved root")
	}
	return r.Proposal.Validate()
}

func (s *Skills) ResolveReviewTarget(cwd string, ref skills.ProposalRef) (SkillReviewTarget, error) {
	root, err := s.scope.ResolveRoot(cwd)
	if err != nil {
		return SkillReviewTarget{}, err
	}
	return SkillReviewTarget{Root: root, Proposal: ref}, nil
}

func (s *Skills) ApproveProposal(ctx context.Context, review SkillReviewTarget) error {
	return s.proposals.ApproveProposal(ctx, review.Root, review.Proposal)
}

func (s *Skills) RejectProposal(ctx context.Context, review SkillReviewTarget) error {
	return s.proposals.RejectProposal(ctx, review.Root, review.Proposal)
}
