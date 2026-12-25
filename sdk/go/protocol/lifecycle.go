package protocol

import "time"

type DiscoverResponse struct {
	Revision string `json:"revision"`
	ServerInfo
	ServerCapabilities
	Actor           Actor           `json:"actor"`
	WorkspaceAccess WorkspaceAccess `json:"workspaceAccess"`
	ServerTime      time.Time       `json:"serverTime"`
	DefaultModel    SessionModel    `json:"defaultModel"`
}

// InstanceID changes on restart. Store identity and command scope do not.
type ServerInfo struct {
	InstanceID string `json:"instanceId"`
	Build      string `json:"build"`
}

type Store struct {
	ID         string `json:"id"`
	Generation string `json:"generation"`
}

//flame:enum
type AccessMode string

const (
	AccessHostOwner AccessMode = "hostOwner"
	AccessRoots     AccessMode = "roots"
)

type WorkspaceAccess struct {
	Mode               AccessMode `json:"mode"`
	Roots              []Root     `json:"roots"`
	DefaultWorkspaceID string     `json:"defaultWorkspaceId,omitempty"`
}
