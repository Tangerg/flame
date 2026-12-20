package delivery

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) skillRoot(ctx context.Context, id string, unavailable error) (string, error) {
	location, err := s.workspaceDiscovery.Require(ctx, id)
	if err != nil {
		return "", workspaceTargetError(err, unavailable)
	}
	return location.Path(), nil
}

func skillReadError(err, unavailable error) error {
	switch {
	case errors.Is(err, plugin.ErrUnavailable), errors.Is(err, plugin.ErrDisabled), errors.Is(err, plugin.ErrStale), errors.Is(err, plugin.ErrCommandUnconfirmed), errors.Is(err, skills.ErrNotFound), errors.Is(err, workspace.ErrSkillUnavailable):
		return unavailable
	default:
		return err
	}
}

func (s *Handler) ListDiscoveredSkills(ctx context.Context, in protocol.DiscoverSkillsRequest) (*protocol.Discovered, error) {
	size, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	path, err := s.skillRoot(ctx, in.WorkspaceID, protocol.ErrWorkspaceUnavailable)
	if err != nil {
		return nil, err
	}
	found, err := s.workspaceSkills.List(ctx, path)
	if err != nil {
		return nil, skillReadError(workspaceTargetError(err, protocol.ErrWorkspaceUnavailable), protocol.ErrWorkflowUnavailable)
	}
	diagnostics := make([]protocol.SkillIssue, 0, len(found.Diagnostics))
	for _, d := range found.Diagnostics {
		diagnostics = append(diagnostics, protocol.SkillIssue{Name: d.Name, Detail: d.Detail})
	}
	page, err := frozenPage(ctx, s, SkillsDiscoveredList, []any{in.WorkspaceID, diagnostics}, in.Cursor, size, func() ([]protocol.Skill, error) {
		out := make([]protocol.Skill, 0, len(found.Skills))
		for _, skill := range found.Skills {
			value, err := presentSkillSummary(skill)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return &protocol.Discovered{Page: *page, Diagnostics: diagnostics}, nil
}

func (s *Handler) GetDiscoveredSkill(ctx context.Context, in protocol.SkillDetailRequest) (*protocol.SkillDetail, error) {
	path, err := s.skillRoot(ctx, in.WorkspaceID, protocol.ErrPathForbidden)
	if err != nil {
		return nil, err
	}
	found, err := s.workspaceSkills.List(ctx, path)
	if err != nil {
		return nil, skillReadError(workspaceTargetError(err, protocol.ErrPathForbidden), protocol.ErrSourceChanged)
	}
	for _, summary := range found.Skills {
		item, err := presentSkillSummary(summary)
		if err != nil {
			return nil, err
		}
		if item.ID != in.SkillID {
			continue
		}
		if item.Version != in.Version {
			return nil, protocol.ErrSourceChanged
		}
		detail, err := s.workspaceSkills.Get(ctx, path, summary.Name)
		if err != nil {
			return nil, skillReadError(workspaceTargetError(err, protocol.ErrPathForbidden), protocol.ErrSourceChanged)
		}
		if detail.SkillSummary != summary {
			return nil, protocol.ErrSourceChanged
		}
		return &protocol.SkillDetail{Skill: item, Path: detail.Path, Instructions: detail.Instructions, Digest: detail.Revision}, nil
	}
	return nil, protocol.ErrSourceChanged
}

func skillProvider(source extension.ContributionSource) (protocol.Source, error) {
	contract, err := skilllearning.Contract()
	if err != nil {
		return protocol.Source{}, err
	}
	return protocol.Source{InstallationID: source.InstallationID, Release: source.Release, ContributionID: source.Contribution, Contract: contract.Config().Reference, ContractDigest: contract.Identity().Digest().String()}, nil
}

func (s *Handler) ListManagedSkills(ctx context.Context, in protocol.ListManagedSkillsRequest) (*protocol.Page[protocol.ManagedSkill], error) {
	size, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	source, err := s.workspaceSkills.LibraryProvider(ctx)
	if err != nil {
		return nil, skillReadError(workspaceTargetError(err, protocol.ErrNotFound), protocol.ErrWorkflowUnavailable)
	}
	provider, err := skillProvider(source)
	if err != nil {
		return nil, err
	}
	return frozenPage(ctx, s, SkillsLibraryList, []any{provider, in.State}, in.Cursor, size, func() ([]protocol.ManagedSkill, error) {
		entries, err := s.workspaceSkills.Managed(ctx)
		if err != nil {
			return nil, skillReadError(workspaceTargetError(err, protocol.ErrNotFound), protocol.ErrWorkflowUnavailable)
		}
		out := make([]protocol.ManagedSkill, 0, len(entries))
		for _, entry := range entries {
			row := presentManagedSkill(entry, provider)
			if in.State == "" || row.State == in.State {
				out = append(out, row)
			}
		}
		return out, nil
	})
}

func presentManagedSkill(entry skills.Entry, provider protocol.Source) protocol.ManagedSkill {
	id := skillIdentity(entry.RootID, entry.Name, protocol.SkillScopeUser, nil)
	version := protocol.ContentDigest(fmt.Appendf(nil, "%q", []string{id, entry.Revision, entry.DirectoryID, string(entry.Lifecycle), provider.InstallationID, provider.Release, provider.ContributionID}))
	return protocol.ManagedSkill{Skill: protocol.Skill{ID: id, RootID: entry.RootID, Name: entry.Name, Description: entry.Description, Scope: protocol.SkillScopeUser, Version: version}, Provider: provider, State: protocol.SkillState(entry.Lifecycle)}
}

func (s *Handler) ListSkillProposals(ctx context.Context, in protocol.ListSkillProposalsRequest) (*protocol.Page[protocol.SkillProposal], error) {
	size, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	path, err := s.skillRoot(ctx, in.WorkspaceID, protocol.ErrNotFound)
	if err != nil {
		return nil, err
	}
	return frozenPage(ctx, s, SkillsProposalsList, []string{in.WorkspaceID, string(in.Status)}, in.Cursor, size, func() ([]protocol.SkillProposal, error) {
		proposals, err := s.workspaceSkills.Proposals(ctx, path)
		if err != nil {
			return nil, skillReadError(workspaceTargetError(err, protocol.ErrNotFound), protocol.ErrWorkflowUnavailable)
		}
		out := make([]protocol.SkillProposal, 0, len(proposals))
		for _, p := range proposals {
			if in.Status != "" && in.Status != protocol.ProposalStatus(p.Status) {
				continue
			}
			row, err := presentSkillProposal(in.WorkspaceID, p)
			if err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		return out, nil
	})
}

func presentSkillProposal(workspaceID string, p skills.ProposalReview) (protocol.SkillProposal, error) {
	scope, ok := presentSkillProposalScope(p.Ref.Scope)
	if !ok {
		return protocol.SkillProposal{}, fmt.Errorf("skills.proposals: unsupported scope %q", p.Ref.Scope)
	}
	origin, ok := presentSkillProposalOrigin(p.Origin)
	if !ok {
		return protocol.SkillProposal{}, fmt.Errorf("skills.proposals: unsupported origin %q", p.Origin)
	}
	author, err := skillProvider(p.Author)
	if err != nil {
		return protocol.SkillProposal{}, err
	}
	row := protocol.SkillProposal{ID: p.Ref.Revision, WorkspaceID: workspaceID, Author: author, Scope: scope, Name: p.Ref.Name, Description: p.Description, Instructions: p.Instructions, Digest: protocol.ContentDigest([]byte(p.Instructions)), Revises: p.Revises, Origin: origin, SourceSessionID: p.SourceSession, Status: protocol.ProposalStatus(p.Status)}
	row.Version = skillProposalVersion(row)
	return row, nil
}

func skillProposalVersion(row protocol.SkillProposal) string {
	return protocol.ContentDigest(fmt.Appendf(nil, "%q", []string{row.ID, row.WorkspaceID, string(row.Status), row.Author.InstallationID, row.Author.Release, row.Author.ContributionID, row.Digest}))
}

func presentSkillProposalScope(scope skills.Scope) (protocol.SkillProposalScope, bool) {
	switch scope {
	case skills.ScopeRepository:
		return protocol.SkillProposalScopeRepository, true
	case skills.ScopeUser:
		return protocol.SkillProposalScopeUser, true
	default:
		return "", false
	}
}

func presentSkillScope(scope skills.Scope) (protocol.SkillScope, bool) {
	switch scope {
	case skills.ScopeRepository:
		return protocol.SkillScopeRepository, true
	case skills.ScopeUser:
		return protocol.SkillScopeUser, true
	default:
		return "", false
	}
}

func presentSkillProposalOrigin(origin skills.ProposalOrigin) (protocol.SkillProposalOrigin, bool) {
	switch origin {
	case skills.ProposalOriginRequested:
		return protocol.SkillProposalOriginRequested, true
	case skills.ProposalOriginMined:
		return protocol.SkillProposalOriginMined, true
	default:
		return "", false
	}
}

func skillIdentity(rootID, name string, scope protocol.SkillScope, release *protocol.ReleaseID) string {
	parts := []string{string(scope), rootID, name}
	if release != nil {
		parts = append(parts, release.InstallationID, release.Release)
	}
	return protocol.ContentDigest(fmt.Appendf(nil, "%q", parts))
}

func presentSkillSummary(summary workspace.SkillSummary) (protocol.Skill, error) {
	value := protocol.Skill{Name: summary.Name, Description: summary.Description, RootID: summary.RootID}
	if release, found := summary.Source.Installation(); found {
		value.Scope = protocol.SkillScopeInstallation
		value.Release = &protocol.ReleaseID{InstallationID: release.InstallationID.String(), Release: release.Digest.String()}
	} else {
		scope, ok := presentSkillScope(summary.Source.Scope())
		if !ok {
			return protocol.Skill{}, fmt.Errorf("delivery: unsupported Skill scope %q", summary.Source.Scope())
		}
		value.Scope = scope
	}
	value.ID = skillIdentity(value.RootID, value.Name, value.Scope, value.Release)
	value.Version = protocol.ContentDigest([]byte(value.ID + summary.Revision))
	return value, nil
}
