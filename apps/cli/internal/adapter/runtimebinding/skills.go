package runtimebinding

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) Discover(ctx context.Context, workspaceID string) (protocol.Discovered, error) {
	var catalog protocol.Discovered
	items, err := c.catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.Skill], error) {
		part, err := c.client.ListDiscoveredSkills(ctx, protocol.DiscoverSkillsRequest{WorkspaceID: workspaceID, PageQuery: page})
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
	slices.SortFunc(items, func(a, b protocol.Skill) int { return strings.Compare(a.Name, b.Name) })
	catalog.Data = items
	return catalog, nil
}

func (c *Connection) InspectSkill(ctx context.Context, workspaceID, name string) (protocol.SkillDetail, error) {
	found, err := c.Discover(ctx, workspaceID)
	if err != nil {
		return protocol.SkillDetail{}, err
	}
	for _, skill := range found.Data {
		if skill.Name != name {
			continue
		}
		detail, err := c.client.GetDiscoveredSkill(ctx, protocol.SkillDetailRequest{WorkspaceID: workspaceID, SkillID: skill.ID, Version: skill.Version})
		if err != nil {
			return protocol.SkillDetail{}, classifyError(err)
		}
		if detail == nil || detail.ID != skill.ID || detail.Version != skill.Version {
			return protocol.SkillDetail{}, runtimeContractViolation("skill detail differs from its selected identity")
		}
		return *detail, nil
	}
	return protocol.SkillDetail{}, conversation.ErrNotFound
}

func (c *Connection) Proposals(ctx context.Context, workspaceID string) ([]protocol.SkillProposal, error) {
	return c.catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.SkillProposal], error) {
		return c.client.ListSkillProposals(ctx, protocol.ListSkillProposalsRequest{WorkspaceID: workspaceID, Status: protocol.ProposalOpen, PageQuery: page})
	}, func(p protocol.SkillProposal) string { return p.ID })
}

func (c *Connection) SetSkillState(ctx context.Context, name string, state protocol.SkillState) error {
	items, err := c.catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.ManagedSkill], error) {
		return c.client.ListManagedSkills(ctx, protocol.ListManagedSkillsRequest{PageQuery: page})
	}, func(item protocol.ManagedSkill) string { return item.Name })
	if err != nil {
		return err
	}
	for _, row := range items {
		if row.Name != name {
			continue
		}
		_, err := c.change(ctx, "skills.setState", row.ID, protocol.SetSkillStateRequest{SkillID: row.ID, Version: row.Version, State: state}, c.client.SetSkillState)
		return err
	}
	return conversation.ErrNotFound
}

func (c *Connection) ReviewSkill(ctx context.Context, proposal protocol.SkillProposal, decision protocol.SkillDecision) (protocol.Publication, error) {
	request := protocol.ReviewSkillRequest{WorkspaceID: proposal.WorkspaceID, ProposalID: proposal.ID, Version: proposal.Version, Digest: proposal.Digest, Author: proposal.Author, Decision: decision}
	result, err := c.change(ctx, "skills.review", proposal.ID, request, c.client.ReviewSkill)
	if err != nil {
		return protocol.Publication{}, err
	}
	if result == nil || result.ProposalID != proposal.ID {
		return protocol.Publication{}, runtimeContractViolation("review returned a different proposal")
	}
	return *result, nil
}
