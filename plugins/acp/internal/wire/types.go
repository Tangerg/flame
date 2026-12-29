package wire

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	Agents     = "flame.acp/agents.v1"
	Registered = "flame.acp/registered.v1"
	List       = "flame.acp/list.v1"
	Create     = "flame.acp/create.v1"
	Open       = "flame.acp/open.v1"
	Get        = "flame.acp/get.v1"
	Prompt     = "flame.acp/prompt.v1"
	Cancel     = "flame.acp/cancel.v1"
	Permission = "flame.acp/permission.v1"
)

type Agent struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Registry string `json:"registry,omitempty"`
	Version  string `json:"version,omitempty"`
}

type AgentsRequest struct{}

type AgentsResponse struct {
	Agents         []Agent `json:"agents"`
	DefaultAgentID string  `json:"defaultAgentId"`
}

type Capabilities struct {
	List   bool `json:"list"`
	Load   bool `json:"load"`
	Resume bool `json:"resume"`
}

type RegisteredRequest struct{}

type RegisteredSessions struct {
	Sessions []SessionSummary `json:"sessions"`
}

type ListRequest struct {
	Locator protocol.Locator `json:"locator"`
	Cursor  string           `json:"cursor,omitempty"`
	AgentID string           `json:"agentId,omitempty"`
}

type NativeSession struct {
	ID        string     `json:"id"`
	Title     string     `json:"title,omitempty"`
	UpdatedAt *time.Time `json:"updatedAt,omitzero"`
}

type NativeSessions struct {
	WorkspaceID  string          `json:"workspaceId"`
	Machine      string          `json:"machine"`
	Agent        string          `json:"agent"`
	Capabilities Capabilities    `json:"capabilities"`
	Rows         []NativeSession `json:"rows"`
	NextCursor   string          `json:"nextCursor,omitempty"`
}

// CreateRequest starts a session with its first prompt, so that no empty one is
// left behind.
type CreateRequest struct {
	Locator protocol.Locator `json:"locator"`
	AgentID string           `json:"agentId,omitempty"`
	Text    string           `json:"text"`
}

const (
	ModeLoad   = "load"
	ModeResume = "resume"
)

type OpenRequest struct {
	NativeID    string `json:"nativeId,omitempty"`
	WorkspaceID string `json:"workspaceId,omitempty"`
	AgentID     string `json:"agentId,omitempty"`
	ID          string `json:"id,omitempty"`
	Mode        string `json:"mode,omitempty" jsonschema:"enum=load,enum=resume"`
}

type SessionRequest struct {
	ID string `json:"id"`
}

type TurnRequest struct {
	ID     string `json:"id"`
	TurnID string `json:"turnId"`
}

type PromptRequest struct {
	ID           string `json:"id"`
	PreviousTurn string `json:"previousTurn,omitempty"`
	Continue     bool   `json:"continue,omitzero"`
	Text         string `json:"text"`
}

type AnswerRequest struct {
	ID           string `json:"id"`
	PermissionID string `json:"permissionId"`
	OptionID     string `json:"optionId"`
}

// SessionReceipt names what a command acted on. Read the session for the rest.
type SessionReceipt struct {
	ID   string `json:"id"`
	Turn *Turn  `json:"turn,omitzero"`
}

const (
	TurnRunning     = "running"
	TurnFinished    = "finished"
	TurnFailed      = "failed"
	TurnUnconfirmed = "unconfirmed"
)

type Turn struct {
	ID              string `json:"id"`
	Status          string `json:"status" jsonschema:"enum=running,enum=finished,enum=failed,enum=unconfirmed"`
	StopReason      string `json:"stopReason,omitempty" jsonschema:"enum=end_turn,enum=max_tokens,enum=max_turn_requests,enum=refusal,enum=cancelled"`
	CancelRequested bool   `json:"cancelRequested"`
}

const (
	UserMessage  = "user"
	AgentMessage = "agent"
	Thought      = "thought"
	ToolCall     = "tool"
	Failure      = "failure"
	Disconnected = "disconnected"
)

// Entry is a message, a thought, a tool call, or what ended a turn early.
type Entry struct {
	Kind string `json:"kind" jsonschema:"enum=user,enum=agent,enum=thought,enum=tool,enum=failure,enum=disconnected"`
	Text string `json:"text,omitempty"`
	// Truncated says that the message went on after the part that is kept.
	Truncated bool  `json:"truncated,omitzero"`
	Tool      *Tool `json:"tool,omitzero"`
}

type Tool struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
	Kind  string `json:"kind,omitempty" jsonschema:"enum=read,enum=edit,enum=delete,enum=move,enum=search,enum=execute,enum=think,enum=fetch,enum=switch_mode,enum=other"`
	// Path is the first of the files that the call is about, and Others is how
	// many more there are.
	Path   string `json:"path,omitempty"`
	Others int    `json:"others,omitzero"`
	Status string `json:"status,omitempty" jsonschema:"enum=pending,enum=in_progress,enum=completed,enum=failed"`
	// Answer is the kind of the option that was chosen when the call asked for
	// permission.
	Answer string `json:"answer,omitempty" jsonschema:"enum=allow_once,enum=allow_always,enum=reject_once,enum=reject_always"`
}

// Event is an entry in its place. Places start at 1 and leave no gap, so a
// history that starts later has lost what came before.
type Event struct {
	Place int64 `json:"place"`
	Entry
}

type Option struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind" jsonschema:"enum=allow_once,enum=allow_always,enum=reject_once,enum=reject_always"`
}

// FileChange is a file before and after the call that asks for permission.
type FileChange struct {
	Path string `json:"path"`
	// Before is absent for a file that does not exist yet.
	Before *string `json:"before,omitzero"`
	After  string  `json:"after"`
}

// PermissionRequest is a question that the agent waits for. ToolID names the call
// that asks, which has an entry of its own.
type PermissionRequest struct {
	ID      string       `json:"id"`
	ToolID  string       `json:"toolId"`
	Input   string       `json:"input,omitempty"`
	Changes []FileChange `json:"changes,omitempty"`
	// Truncated says that the call holds more than Input and Changes show.
	Truncated bool     `json:"truncated,omitzero"`
	Options   []Option `json:"options"`
}

type SessionOrigin struct {
	WorkspaceID string `json:"workspaceId"`
	ID          string `json:"id"`
	NativeID    string `json:"nativeId"`
	CWD         string `json:"cwd"`
	Machine     string `json:"machine"`
	Agent       string `json:"agent"`
	AgentID     string `json:"agentId"`
}

type SessionState struct {
	Title     string    `json:"title,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
	Turn      *Turn     `json:"turn,omitzero"`
}

type SessionSummary struct {
	SessionOrigin
	SessionState
	Connected bool `json:"connected"`
	// Waiting says that the agent cannot go on before a permission is answered.
	Waiting bool `json:"waiting"`
}

type Session struct {
	SessionSummary
	Capabilities *Capabilities       `json:"capabilities,omitzero"`
	Permissions  []PermissionRequest `json:"permissions"`
	Events       []Event             `json:"events"`
}
