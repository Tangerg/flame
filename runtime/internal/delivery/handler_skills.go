package delivery

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/skill"
)

func (h *handler) skillRoot(ctx context.Context, id string, unavailable error) (session.Workspace, error) {
	location, err := h.WorkspaceDiscovery.Require(ctx, id)
	if err != nil {
		return session.Workspace{}, wireWorkspaceTargetError(err, unavailable)
	}
	return location, nil
}

func wireSkillReadError(err, outside error) error {
	if errors.Is(err, plugin.ErrStale) || errors.Is(err, skills.ErrNotFound) || errors.Is(err, workspace.ErrSkillUnavailable) {
		return protocol.ErrSourceChanged
	}
	return wirePluginProviderError(wireWorkspaceTargetError(err, outside), protocol.ErrPluginRefused)
}

func (h *handler) ListDiscoveredSkills(ctx context.Context, in protocol.DiscoverSkillsRequest) (*protocol.Discovered, error) {
	root, err := h.skillRoot(ctx, in.WorkspaceID, protocol.ErrWorkspaceUnavailable)
	if err != nil {
		return nil, err
	}
	found, err := h.WorkspaceSkills.List(ctx, root)
	if err != nil {
		return nil, wireSkillReadError(err, protocol.ErrWorkspaceUnavailable)
	}
	diagnostics := make([]protocol.SkillIssue, 0, len(found.Diagnostics))
	for _, d := range found.Diagnostics {
		diagnostics = append(diagnostics, protocol.SkillIssue{Name: d.Name, Detail: d.Detail})
	}
	out := make([]protocol.Skill, 0, len(found.Skills))
	for _, summary := range found.Skills {
		out = append(out, presentSkillSummary(summary))
	}
	page, err := catalogPage(ctx, h, out, SkillsDiscoveredList, in.PageQuery, in.WorkspaceID, func(v protocol.Skill) string { return v.ID })
	if err != nil {
		return nil, err
	}
	return &protocol.Discovered{Page: *page, Diagnostics: diagnostics}, nil
}

func (h *handler) GetDiscoveredSkill(ctx context.Context, in protocol.SkillDetailRequest) (*protocol.SkillDetail, error) {
	root, err := h.skillRoot(ctx, in.WorkspaceID, protocol.ErrPathForbidden)
	if err != nil {
		return nil, err
	}
	detail, err := h.WorkspaceSkills.Get(ctx, root, in.SkillID)
	if err != nil {
		return nil, wireSkillReadError(err, protocol.ErrPathForbidden)
	}
	item := presentSkillSummary(detail.SkillSummary)
	if item.Version != in.Version {
		return nil, protocol.ErrSourceChanged
	}
	return &protocol.SkillDetail{Skill: item, Path: detail.Path, Instructions: detail.Instructions, Digest: detail.Revision}, nil
}

func (h *handler) ListManagedSkills(ctx context.Context, in protocol.ListManagedSkillsRequest) (*protocol.Page[protocol.ManagedSkill], error) {
	entries, err := h.WorkspaceSkills.Managed(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.ManagedSkill, 0, len(entries))
	for _, entry := range entries {
		row := presentManagedSkill(entry)
		if in.State == "" || row.State == in.State {
			out = append(out, row)
		}
	}
	return catalogPage(ctx, h, out, SkillsLibraryList, in.PageQuery, in.State, func(v protocol.ManagedSkill) string { return v.ID })
}

func presentManagedSkill(entry skills.Entry) protocol.ManagedSkill {
	return protocol.ManagedSkill{ID: entry.ID(), RootID: entry.RootID, Name: entry.Name, Description: entry.Description, Version: entry.Version(), State: protocol.SkillState(entry.Lifecycle)}
}

func (h *handler) ListSkillProposals(ctx context.Context, in protocol.ListSkillProposalsRequest) (*protocol.Page[protocol.SkillProposal], error) {
	root, err := h.skillRoot(ctx, in.WorkspaceID, protocol.ErrNotFound)
	if err != nil {
		return nil, err
	}
	reviews, err := h.WorkspaceSkills.Reviews(ctx, root, skill.ReviewStatus(in.Status))
	if err != nil {
		return nil, wireSkillReadError(err, protocol.ErrNotFound)
	}
	out := make([]protocol.SkillProposal, 0, len(reviews))
	for _, review := range reviews {
		row, err := presentSkillProposal(in.WorkspaceID, review)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return catalogPage(ctx, h, out, SkillsProposalsList, in.PageQuery, []string{in.WorkspaceID, string(in.Status)}, func(v protocol.SkillProposal) string { return v.ID })
}

func presentSkillProposal(workspaceID string, review workspace.SkillReview) (protocol.SkillProposal, error) {
	p := review.Proposal
	scope, ok := presentSkillProposalScope(p.Scope)
	if !ok {
		return protocol.SkillProposal{}, fmt.Errorf("delivery: unsupported skill proposal scope %q", p.Scope)
	}
	origin, ok := presentSkillProposalOrigin(p.Origin)
	if !ok {
		return protocol.SkillProposal{}, fmt.Errorf("delivery: unsupported skill proposal origin %q", p.Origin)
	}
	row := protocol.SkillProposal{ID: review.Revision, WorkspaceID: workspaceID, Author: presentChoice(review.Author), Scope: scope, Name: p.Name, Description: p.Description, Instructions: p.Instructions, Digest: p.Digest(), Revises: p.Revises(), Origin: origin, SourceSessionID: p.SourceSession, Status: protocol.ProposalStatus(review.Status)}
	row.Version = skillProposalVersion(row)
	return row, nil
}

func skillProposalVersion(row protocol.SkillProposal) string {
	return protocol.ContentDigest(fmt.Appendf(nil, "%q", []string{row.ID, row.WorkspaceID, string(row.Status), row.Author.InstallationID, row.Author.ContributionID, row.Author.ContractDigest, row.Digest}))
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

func presentSkillSummary(summary workspace.SkillSummary) protocol.Skill {
	value := protocol.Skill{
		ID: summary.Source.ID(summary.Name), Name: summary.Name, Description: summary.Description,
		Scope: protocol.SkillScope(summary.Source.Scope()), RootID: summary.Source.RootID(),
	}
	if release, found := summary.Source.Installation(); found {
		value.Release = &protocol.ReleaseID{InstallationID: release.InstallationID.String(), Release: release.Digest.String()}
	}
	value.Version = protocol.ContentDigest([]byte(value.ID + summary.Revision))
	return value
}
