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
	MCPStatusTimedOut              MCPStatusProblemType = "mcp_timed_out"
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
	ID      string `json:"id"`
	Version string `json:"version"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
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
	Env           map[string]SecretState `json:"env,omitzero"`
	WorkspaceID   string                 `json:"workspaceId,omitempty"`
}

// MCPStatus says how a server's connection stands, or how one that was made to
// test the server ended.
type MCPStatus struct {
	State     MCPServerState `json:"state"`
	ToolCount *int           `json:"toolCount,omitzero"`
	Problem   *FailureData   `json:"problem,omitzero"`
}

// MCPServer is a server that the user connected. Its name identifies it.
type MCPServer struct {
	MCPStatus
	Name        string        `json:"name"`
	Version     string        `json:"version"`
	Description string        `json:"description"`
	Enabled     bool          `json:"enabled"`
	Connection  MCPConnection `json:"connection"`
	// HandshakeMS is how long the server may take to connect and to list its tools.
	HandshakeMS      int64  `json:"handshakeMs"`
	CurrentAttemptID string `json:"currentAttemptId,omitempty"`
}
type MCPServerDraft struct {
	Name        string                        `json:"name"`
	Description string                        `json:"description,omitempty"`
	Enabled     bool                          `json:"enabled"`
	Connection  MCPConnectionWrite            `json:"connection"`
	HandshakeMS duration.PositiveMilliseconds `json:"handshakeMs"`
}
type MCPServerTarget struct {
	Server  string `json:"server"`
	Version string `json:"version"`
}
type ListMCPServersRequest struct {
	PageQuery
	Server string `json:"server,omitempty"`
}
type UpdateMCPServerRequest struct {
	MCPServerTarget
	Description *string                        `json:"description,omitzero"`
	Enabled     *bool                          `json:"enabled,omitzero"`
	Connection  *MCPConnectionWrite            `json:"connection,omitzero"`
	HandshakeMS *duration.PositiveMilliseconds `json:"handshakeMs,omitzero"`
}
type TestMCPServerRequest struct {
	Server  string          `json:"server,omitempty"`
	Version string          `json:"version,omitempty"`
	Draft   *MCPServerDraft `json:"draft,omitzero"`
}
type MCPAuthorization struct {
	ID         string                `json:"id"`
	Server     string                `json:"server"`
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

// MCPResource is something that a server offers to read. Its URITemplate stands
// for many of them, and a URI for one.
type MCPResource struct {
	URI         string `json:"uri,omitempty"`
	URITemplate string `json:"uriTemplate,omitempty"`
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	MediaType   string `json:"mediaType,omitempty"`
	Bytes       string `json:"bytes,omitempty"`
}

// ListMCPResourcesRequest starts From the Next of an earlier part.
type ListMCPResourcesRequest struct {
	Server string `json:"server"`
	From   string `json:"from,omitempty"`
}

// MCPResources is a part of what a server offers. The server decides how long a
// part is and where the next one starts. The last part holds the templates.
type MCPResources struct {
	Resources []MCPResource `json:"resources"`
	Next      string        `json:"next,omitempty"`
}
type ReadMCPResourceRequest struct {
	Server string `json:"server"`
	URI    string `json:"uri"`
}

// MCPResourceContent is one part of a resource. A directory can have many.
type MCPResourceContent struct {
	URI       string  `json:"uri"`
	MediaType string  `json:"mediaType,omitempty"`
	Text      *string `json:"text,omitzero"`
	Data      []byte  `json:"data,omitzero"`
}
type MCPResourceContents struct {
	Contents []MCPResourceContent `json:"contents"`
}
