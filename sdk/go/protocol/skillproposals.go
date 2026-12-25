package protocol

import "github.com/Tangerg/flame/sdk/go/skill"

//flame:enum
type SkillProposalOrigin string

const (
	SkillProposalOriginRequested SkillProposalOrigin = SkillProposalOrigin(skill.Requested)
	SkillProposalOriginMined     SkillProposalOrigin = SkillProposalOrigin(skill.Mined)
)

//flame:enum
type SkillProposalScope string

const (
	SkillProposalScopeRepository SkillProposalScope = SkillProposalScope(skill.Repository)
	SkillProposalScopeUser       SkillProposalScope = SkillProposalScope(skill.User)
)

//flame:enum
type ProposalStatus string

const (
	ProposalOpen     ProposalStatus = ProposalStatus(skill.Open)
	ProposalApproved ProposalStatus = ProposalStatus(skill.Approved)
	ProposalRejected ProposalStatus = ProposalStatus(skill.Rejected)
)

//flame:enum
type SkillDecision string

const (
	SkillApprove SkillDecision = "approve"
	SkillReject  SkillDecision = "reject"
)

//flame:enum
type PublicationState string

const (
	PublicationNotRequired PublicationState = "notRequired"
	PublicationPrepared    PublicationState = "prepared"
	PublicationPublished   PublicationState = "published"
	PublicationFailed      PublicationState = "failed"
	PublicationUnknown     PublicationState = "unknown"
)

//flame:enum
type PublicationDecision string

const (
	PublicationApproved PublicationDecision = "approved"
	PublicationRejected PublicationDecision = "rejected"
)

type SkillProposal struct {
	ID              string              `json:"id"`
	Version         string              `json:"version"`
	Author          BindingChoice       `json:"author"`
	WorkspaceID     string              `json:"workspaceId"`
	Scope           SkillProposalScope  `json:"scope"`
	Name            string              `json:"name"`
	Description     string              `json:"description"`
	Instructions    string              `json:"instructions"`
	Digest          string              `json:"digest"`
	Revises         bool                `json:"revises"`
	Origin          SkillProposalOrigin `json:"origin"`
	SourceSessionID string              `json:"sourceSessionId,omitempty"`
	Status          ProposalStatus      `json:"status"`
}
type Publication struct {
	ProposalID string              `json:"proposalId"`
	Version    string              `json:"version"`
	Decision   PublicationDecision `json:"decision"`
	State      PublicationState    `json:"state"`
	Skill      *Skill              `json:"skill,omitzero"`
	Problem    *FailureData        `json:"problem,omitzero"`
}
type ListSkillProposalsRequest struct {
	PageQuery
	WorkspaceID string         `json:"workspaceId"`
	Status      ProposalStatus `json:"status,omitzero"`
}
type ReviewSkillRequest struct {
	WorkspaceID string        `json:"workspaceId"`
	ProposalID  string        `json:"proposalId"`
	Version     string        `json:"version"`
	Author      BindingChoice `json:"author"`
	Digest      string        `json:"digest"`
	Decision    SkillDecision `json:"decision"`
}
