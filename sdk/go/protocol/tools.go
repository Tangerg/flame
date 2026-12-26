package protocol

import (
	"encoding/json/jsontext"
	"time"
)

//flame:enum
type ToolOrigin string

const (
	ToolBuiltin ToolOrigin = "builtin"
	ToolMCP     ToolOrigin = "mcp"
)

type ToolID struct {
	Name        string     `json:"name"`
	Origin      ToolOrigin `json:"origin"`
	Version     string     `json:"version"`
	Fingerprint string     `json:"fingerprint"`
	ServerID    string     `json:"serverId,omitempty"`
}

//flame:enum
type ToolSafety string

const (
	ToolRead     ToolSafety = "read"
	ToolEdit     ToolSafety = "edit"
	ToolExec     ToolSafety = "exec"
	ToolNetwork  ToolSafety = "network"
	ToolExternal ToolSafety = "external"
)

//flame:enum
type MatchField string

const (
	MatchPath      MatchField = "path"
	MatchCommand   MatchField = "command"
	MatchTools     MatchField = "tools"
	MatchArguments MatchField = "arguments"
)

// Tool is an entry of the Tool catalog. Name is the name under which a model
// calls it; Identity says what it is at its source.
type Tool struct {
	Identity    ToolID         `json:"identity"`
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	Input       jsontext.Value `json:"input"`
	Output      jsontext.Value `json:"output,omitzero"`
	Safety      ToolSafety     `json:"safety"`
	Diagnostic  bool           `json:"diagnostic"`
	// Enabled says whether a new Run is offered the Tool.
	Enabled     bool         `json:"enabled"`
	MatchFields []MatchField `json:"matchFields"`
}

type ListToolsRequest struct {
	PageQuery
	WorkspaceID string `json:"workspaceId,omitempty"`
	SessionID   string `json:"sessionId,omitempty"`
}

// ToolSwitch turns a Tool of a plugin or an MCP server on or off for new Runs.
type ToolSwitch struct {
	Tool    ToolID `json:"tool"`
	Enabled bool   `json:"enabled"`
}

type InspectToolRequest struct {
	Tool        ToolID         `json:"tool"`
	WorkspaceID string         `json:"workspaceId"`
	Arguments   jsontext.Value `json:"arguments"`
}

type Diagnostic struct {
	Tool       ToolID         `json:"tool"`
	Output     jsontext.Value `json:"output"`
	ObservedAt time.Time      `json:"observedAt"`
}
