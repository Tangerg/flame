// Code generated from Scope's JSON wire models. DO NOT EDIT.

package scopewire

import (
	"encoding/json/jsontext"
	"github.com/Tangerg/flame/sdk/go/instant"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/media"
	"github.com/Tangerg/scope/core/metadata"
	"github.com/Tangerg/scope/core/tool"
)

type mediaSourceWire struct {
	Kind  media.SourceKind `json:"kind"`
	Bytes string           `json:"bytes,omitempty"`
	URI   string           `json:"uri,omitempty"`
	Ref   string           `json:"ref,omitempty"`
}

type mediaMediaWire struct {
	MIME     string          `json:"mime,omitzero"`
	Source   mediaSourceWire `json:"source"`
	ID       string          `json:"id,omitempty"`
	Name     string          `json:"name,omitempty"`
	Metadata metadata.Map    `json:"metadata,omitzero"`
}

type contentBlockWire struct {
	Kind      content.Kind       `json:"kind"`
	Text      string             `json:"text,omitempty"`
	Media     *mediaMediaWire    `json:"media,omitzero"`
	Citations []content.Citation `json:"citations,omitempty"`
	Metadata  metadata.Map       `json:"metadata,omitzero"`
}

type toolOutputWire struct {
	Content []contentBlockWire `json:"content,omitempty"`
	Details jsontext.Value     `json:"details,omitzero"`
}

type chatToolResultWire struct {
	ID        string                    `json:"id"`
	Name      string                    `json:"name"`
	Output    toolOutputWire            `json:"output"`
	IsError   bool                      `json:"is_error,omitzero"`
	Discovery *chat.ToolDiscoveryResult `json:"discovery,omitzero"`
}

type chatPartWire struct {
	Kind           chat.PartKind           `json:"kind"`
	Text           string                  `json:"text,omitempty"`
	Media          *mediaMediaWire         `json:"media,omitzero"`
	ReasoningState string                  `json:"reasoning_state,omitempty"`
	ToolCall       *chat.ToolCall          `json:"tool_call,omitzero"`
	ToolResult     *chatToolResultWire     `json:"tool_result,omitzero"`
	Discovery      *chat.ToolDiscoveryItem `json:"tool_discovery,omitzero"`
	Citations      []content.Citation      `json:"citations,omitempty"`
	Metadata       metadata.Map            `json:"metadata,omitzero"`
}

type chatMessageWire struct {
	Role     chat.Role      `json:"role"`
	Parts    []chatPartWire `json:"parts"`
	Metadata metadata.Map   `json:"metadata,omitzero"`
}

type chatOptionsWire struct {
	Model            string               `json:"model,omitempty"`
	OutputFormat     *chat.OutputFormat   `json:"output_format,omitzero"`
	FrequencyPenalty *modelNumber         `json:"frequency_penalty,omitzero"`
	MaxOutputTokens  *int64               `json:"max_output_tokens,omitzero"`
	PresencePenalty  *modelNumber         `json:"presence_penalty,omitzero"`
	ReasoningEffort  chat.ReasoningEffort `json:"reasoning_effort,omitempty"`
	Stop             []string             `json:"stop,omitzero"`
	Temperature      *modelNumber         `json:"temperature,omitzero"`
	TopK             *int64               `json:"top_k,omitzero"`
	TopP             *modelNumber         `json:"top_p,omitzero"`
	Extensions       metadata.Extensions  `json:"extensions,omitzero"`
}

type chatRequestWire struct {
	Messages   []chatMessageWire   `json:"messages"`
	Tools      []tool.Definition   `json:"tools,omitempty"`
	Discovery  *chat.ToolDiscovery `json:"tool_discovery,omitzero"`
	ToolChoice *chat.ToolChoice    `json:"tool_choice,omitzero"`
	Options    chatOptionsWire     `json:"options,omitzero"`
}

type chatOutputWire struct {
	Message      *chatMessageWire  `json:"message,omitzero"`
	FinishReason chat.FinishReason `json:"finish_reason,omitempty"`
}

type chatResponseMetadataWire struct {
	ID                 string            `json:"id,omitempty"`
	Model              string            `json:"model,omitempty"`
	NativeFinishReason string            `json:"native_finish_reason,omitempty"`
	Usage              *chat.Usage       `json:"usage,omitzero"`
	CreatedAt          instant.Timestamp `json:"created_at,omitzero"`
	Extra              metadata.Map      `json:"extra,omitzero"`
}

type chatResponseWire struct {
	Output   *chatOutputWire           `json:"output,omitzero"`
	Metadata *chatResponseMetadataWire `json:"metadata,omitzero"`
}

type chatPartDeltaWire struct {
	Index          int                     `json:"index,omitzero"`
	Kind           chat.PartDeltaKind      `json:"kind"`
	Text           string                  `json:"text,omitempty"`
	Media          *mediaMediaWire         `json:"media,omitzero"`
	ReasoningState string                  `json:"reasoning_state,omitempty"`
	ToolCall       *chat.ToolCallDelta     `json:"tool_call,omitzero"`
	Discovery      *chat.ToolDiscoveryItem `json:"tool_discovery,omitzero"`
	Citation       *content.Citation       `json:"citation,omitzero"`
	Metadata       metadata.Map            `json:"metadata,omitzero"`
}

type chatResponseDeltaWire struct {
	Parts           []chatPartDeltaWire       `json:"parts,omitempty"`
	MessageMetadata metadata.Map              `json:"message_metadata,omitzero"`
	FinishReason    chat.FinishReason         `json:"finish_reason,omitempty"`
	Metadata        *chatResponseMetadataWire `json:"metadata,omitzero"`
}
