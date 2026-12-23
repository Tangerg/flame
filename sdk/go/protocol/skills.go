package protocol

import "github.com/Tangerg/flame/sdk/go/skill"

//flame:enum
type SkillScope string

const (
	SkillScopeRepository   SkillScope = SkillScope(skill.Repository)
	SkillScopeUser         SkillScope = SkillScope(skill.User)
	SkillScopeInstallation SkillScope = SkillScope(skill.Installation)
)

type Skill struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Scope       SkillScope `json:"scope"`
	RootID      string     `json:"rootId,omitempty"`
	Release     *ReleaseID `json:"release,omitzero"`
	Version     string     `json:"version"`
}

//flame:enum
type SkillState string

const (
	SkillActive   SkillState = "active"
	SkillArchived SkillState = "archived"
)

type ManagedSkill struct {
	ID          string     `json:"id"`
	RootID      string     `json:"rootId"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Version     string     `json:"version"`
	State       SkillState `json:"state"`
}
type SkillIssue struct {
	Name   string `json:"name"`
	Detail string `json:"detail"`
}
type Discovered struct {
	Page[Skill]
	Diagnostics []SkillIssue `json:"diagnostics"`
}
type SkillDetail struct {
	Skill
	Path         string `json:"path"`
	Instructions string `json:"instructions"`
	Digest       string `json:"digest"`
}
type DiscoverSkillsRequest struct {
	PageQuery
	WorkspaceID string `json:"workspaceId"`
}
type SkillDetailRequest struct {
	WorkspaceID string `json:"workspaceId"`
	SkillID     string `json:"skillId"`
	Version     string `json:"version"`
}
type ListManagedSkillsRequest struct {
	PageQuery
	State SkillState `json:"state,omitzero"`
}
type SetSkillStateRequest struct {
	SkillID string     `json:"skillId"`
	Version string     `json:"version"`
	State   SkillState `json:"state"`
}
