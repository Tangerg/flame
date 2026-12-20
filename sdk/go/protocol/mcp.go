package protocol

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/duration"
)

//flame:enum
type MCPStatusProblemType string

const (
	MCPStatusAuthorizationRequired MCPStatusProblemType = "mcp_authorization_required"
	MCPStatusAuthorizationFailed   MCPStatusProblemType = "mcp_authorization_failed"
	MCPStatusDialFailed            MCPStatusProblemType = "mcp_dial_failed"
	MCPStatusToolDiscoveryFailed   MCPStatusProblemType = "mcp_tool_discovery_failed"
	MCPStatusConfigurationFailed   MCPStatusProblemType = "mcp_configuration_failed"
)

//flame:enum
type MCPOrigin string

const (
	MCPOriginUser         MCPOrigin = "user"
	MCPOriginInstallation MCPOrigin = "installation"
)

//flame:enum
type MCPServerState string

const (
	MCPServerDisabled              MCPServerState = "disabled"
	MCPServerDisconnected          MCPServerState = "disconnected"
	MCPServerConnecting            MCPServerState = "connecting"
	MCPServerAuthorizationRequired MCPServerState = "authorizationRequired"
	MCPServerReady                 MCPServerState = "ready"
	MCPServerFailed                MCPServerState = "failed"
)

//flame:enum
type MCPTransport string

const (
	MCPTransportStdio MCPTransport = "stdio"
	MCPTransportHTTP  MCPTransport = "http"
)

//flame:enum
type MCPAuthorizationState string

const (
	MCPAuthorizationPending     MCPAuthorizationState = "pending"
	MCPAuthorizationAuthorizing MCPAuthorizationState = "authorizing"
	MCPAuthorizationConnected   MCPAuthorizationState = "connected"
	MCPAuthorizationDenied      MCPAuthorizationState = "denied"
	MCPAuthorizationExpired     MCPAuthorizationState = "expired"
	MCPAuthorizationFailed      MCPAuthorizationState = "failed"
	MCPAuthorizationCanceled    MCPAuthorizationState = "canceled"
)

type Executable struct {
	ID      string     `json:"id"`
	Version string     `json:"version"`
	Label   string     `json:"label"`
	Source  *ReleaseID `json:"source,omitzero"`
	Enabled bool       `json:"enabled"`
}
type WriteRef struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}
type MCPConnectionWrite struct {
	Transport     MCPTransport          `json:"transport"`
	URL           string                `json:"url,omitempty"`
	Headers       map[string]SecretEdit `json:"headers,omitzero"`
	Authorization *SecretEdit           `json:"authorization,omitzero"`
	Executable    *WriteRef             `json:"executable,omitzero"`
	Args          []string              `json:"args,omitzero"`
	Env           map[string]SecretEdit `json:"env,omitzero"`
	WorkspaceID   string                `json:"workspaceId,omitempty"`
}
type MCPConnection struct {
	Transport     MCPTransport           `json:"transport"`
	URL           string                 `json:"url,omitempty"`
	Headers       map[string]SecretState `json:"headers,omitzero"`
	Authorization *SecretState           `json:"authorization,omitzero"`
	Executable    *Executable            `json:"executable,omitzero"`
	Args          []string               `json:"args,omitzero"`
	Env           map[string]SecretState `json:"env,omitzero"`
	WorkspaceID   string                 `json:"workspaceId,omitempty"`
}
type MCPServer struct {
	ID               string         `json:"id"`
	Version          string         `json:"version"`
	Name             string         `json:"name"`
	Origin           MCPOrigin      `json:"origin"`
	Release          *ReleaseID     `json:"release,omitzero"`
	Editable         bool           `json:"editable"`
	Description      string         `json:"description"`
	Enabled          bool           `json:"enabled"`
	Connection       MCPConnection  `json:"connection"`
	HandshakeMS      int64          `json:"handshakeMs"`
	State            MCPServerState `json:"state"`
	ToolCount        *int           `json:"toolCount,omitzero"`
	CurrentAttemptID string         `json:"currentAttemptId,omitempty"`
	Problem          *FailureData   `json:"problem,omitzero"`
}
type MCPServerDraft struct {
	Name        string                        `json:"name"`
	Description string                        `json:"description,omitempty"`
	Enabled     bool                          `json:"enabled"`
	Connection  MCPConnectionWrite            `json:"connection"`
	HandshakeMS duration.PositiveMilliseconds `json:"handshakeMs"`
}
type MCPServerTarget struct {
	ServerID string `json:"serverId"`
	Version  string `json:"version"`
}
type ListMCPServersRequest struct {
	PageQuery
	ServerID string    `json:"serverId,omitempty"`
	Origin   MCPOrigin `json:"origin,omitzero"`
}
type UpdateMCPServerRequest struct {
	MCPServerTarget
	Description *string                        `json:"description,omitzero"`
	Enabled     *bool                          `json:"enabled,omitzero"`
	Connection  *MCPConnectionWrite            `json:"connection,omitzero"`
	HandshakeMS *duration.PositiveMilliseconds `json:"handshakeMs,omitzero"`
}
type TestMCPServerRequest struct {
	ServerID string          `json:"serverId,omitempty"`
	Version  string          `json:"version,omitempty"`
	Draft    *MCPServerDraft `json:"draft,omitzero"`
}
type MCPExposure struct {
	Version   string `json:"version"`
	ServerID  string `json:"serverId"`
	ToolID    string `json:"toolId"`
	Enabled   bool   `json:"enabled"`
	Effective bool   `json:"effective"`
	Reason    string `json:"reason,omitempty"`
}
type MCPTool struct {
	ID          string         `json:"id"`
	ServerID    string         `json:"serverId"`
	Name        string         `json:"name"`
	ModelName   string         `json:"modelName"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description,omitempty"`
	Input       map[string]any `json:"input,omitzero"`
	Conflicts   []ToolID       `json:"conflicts"`
	Available   bool           `json:"available"`
	Exposure    MCPExposure    `json:"exposure"`
}
type ListMCPToolsRequest struct {
	PageQuery
	ServerID string `json:"serverId,omitempty"`
	Search   string `json:"search,omitempty"`
}
type ListMCPExposureRequest struct {
	PageQuery
	ServerID string `json:"serverId"`
}
type SetMCPToolExposureRequest struct {
	ServerID string `json:"serverId"`
	ToolID   string `json:"toolId"`
	Version  string `json:"version"`
	Enabled  bool   `json:"enabled"`
}
type MCPAuthorization struct {
	ID         string                `json:"id"`
	ServerID   string                `json:"serverId"`
	Version    string                `json:"version"`
	State      MCPAuthorizationState `json:"state"`
	CreatedAt  time.Time             `json:"createdAt"`
	ExpiresAt  time.Time             `json:"expiresAt"`
	FinishedAt *time.Time            `json:"finishedAt,omitzero"`
	Problem    *FailureData          `json:"problem,omitzero"`
}
type MCPAuthDetail struct {
	Attempt          MCPAuthorization `json:"attempt"`
	AuthorizationURL string           `json:"authorizationUrl,omitempty"`
}
type MCPAuthorizationRequest struct {
	AttemptID string `json:"attemptId"`
}
