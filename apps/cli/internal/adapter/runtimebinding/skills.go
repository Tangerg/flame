package runtimebinding

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) Discover(ctx context.Context, workspaceID string) (protocol.Discovered, error) {
	var catalog protocol.Discovered
	items, err := catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.Skill], error) {
		part, err := r.client.ListDiscoveredSkills(ctx, protocol.DiscoverSkillsRequest{WorkspaceID: workspaceID, PageQuery: page})
		if err != nil {
			return nil, err
		}
		if page.Cursor == "" {
			catalog.Diagnostics = part.Diagnostics
		}
		return &part.Page, nil
	}, func(skill protocol.Skill) string { return skill.ID })
	if err != nil {
		return protocol.Discovered{}, err
	}
	if err := requireUniqueIdentities("list discovered skills", items, func(skill protocol.Skill) string { return skill.Name }); err != nil {
		return protocol.Discovered{}, err
	}
	catalog.Data = items
	return catalog, nil
}

func (r *Connection) InspectSkill(ctx context.Context, workspaceID, name string) (protocol.SkillDetail, error) {
	found, err := r.Discover(ctx, workspaceID)
	if err != nil {
		return protocol.SkillDetail{}, err
	}
	for _, skill := range found.Data {
		if skill.Name != name {
			continue
		}
		detail, err := r.client.GetDiscoveredSkill(ctx, protocol.SkillDetailRequest{WorkspaceID: workspaceID, SkillID: skill.ID, Version: skill.Version})
		if err != nil {
			return protocol.SkillDetail{}, classifyError(err)
		}
		if detail == nil || detail.ID != skill.ID || detail.Version != skill.Version {
			return protocol.SkillDetail{}, runtimeContractViolation("skill detail differs from its selected identity")
		}
		return *detail, nil
	}
	return protocol.SkillDetail{}, fmt.Errorf("skill %q not found", name)
}

func (r *Connection) Proposals(ctx context.Context, workspaceID string) ([]protocol.SkillProposal, error) {
	return catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.SkillProposal], error) {
		return r.client.ListSkillProposals(ctx, protocol.ListSkillProposalsRequest{WorkspaceID: workspaceID, Status: protocol.ProposalOpen, PageQuery: page})
	}, func(p protocol.SkillProposal) string { return p.ID })
}

func (r *Connection) SetSkillState(ctx context.Context, name string, state protocol.SkillState) error {
	items, err := catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.ManagedSkill], error) {
		return r.client.ListManagedSkills(ctx, protocol.ListManagedSkillsRequest{PageQuery: page})
	}, func(item protocol.ManagedSkill) string { return item.Name })
	if err != nil {
		return err
	}
	for _, row := range items {
		if row.Name != name {
			continue
		}
		_, err := r.submit(ctx, "skills.setState", protocol.SetSkillStateRequest{SkillID: row.ID, Version: row.Version, Provider: row.Provider, State: state}, r.client.SetSkillState)
		return classifyError(err)
	}
	return fmt.Errorf("managed skill %q not found", name)
}

func (r *Connection) ReviewSkill(ctx context.Context, proposal protocol.SkillProposal, decision protocol.SkillDecision) (protocol.Publication, error) {
	request := protocol.ReviewSkillRequest{WorkspaceID: proposal.WorkspaceID, ProposalID: proposal.ID, Version: proposal.Version, Digest: proposal.Digest, Author: proposal.Author, Decision: decision}
	result, err := r.submit(ctx, "skills.review", request, r.client.ReviewSkill)
	if err != nil {
		return protocol.Publication{}, classifyError(err)
	}
	if result == nil || result.ProposalID != proposal.ID {
		return protocol.Publication{}, runtimeContractViolation("review returned a different proposal")
	}
	return *result, nil
}
