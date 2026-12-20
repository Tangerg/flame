package protocol

import (
	"encoding/json/jsontext"
	"time"
)

//flame:enum
type ToolOrigin string

const (
	ToolBuiltin ToolOrigin = "builtin"
	ToolPlugin  ToolOrigin = "plugin"
	ToolMCP     ToolOrigin = "mcp"
)

type ToolID struct {
	Name        string     `json:"name"`
	Origin      ToolOrigin `json:"origin"`
	Version     string     `json:"version"`
	Fingerprint string     `json:"fingerprint"`
	Source      *Source    `json:"source,omitzero"`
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

type Tool struct {
	Identity    ToolID         `json:"identity"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Input       jsontext.Value `json:"input"`
	Output      jsontext.Value `json:"output,omitzero"`
	Safety      ToolSafety     `json:"safety"`
	Diagnostic  bool           `json:"diagnostic"`
	MatchFields []MatchField   `json:"matchFields"`
	Available   bool           `json:"available"`
}

type ListToolsRequest struct {
	PageQuery
	WorkspaceID    string `json:"workspaceId,omitempty"`
	SessionID      string `json:"sessionId,omitempty"`
	DiagnosticOnly bool   `json:"diagnosticOnly,omitzero"`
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
