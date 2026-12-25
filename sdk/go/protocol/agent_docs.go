package protocol

//flame:enum
type GuidanceScope string

const (
	GuidanceScopeCWD            GuidanceScope = "cwd"
	GuidanceScopeRepositoryRoot GuidanceScope = "repositoryRoot"
	GuidanceScopeHome           GuidanceScope = "home"
)

type Guidance struct {
	Path    string        `json:"path"`
	RootID  string        `json:"rootId"`
	Scope   GuidanceScope `json:"scope"`
	Version string        `json:"version"`
}
type ListGuidanceRequest struct {
	PageQuery
	WorkspaceID string `json:"workspaceId"`
}
