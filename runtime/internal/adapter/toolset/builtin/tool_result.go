package builtin

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/Tangerg/flame/packages/go-sdk/identity"

	builtincontract "github.com/Tangerg/flame/packages/go-sdk/builtin"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/scope/core/jsonschema"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/samber/lo"
)

const maxToolResultWindowBytes = 20_000

const toolResultDescription = `Read omitted bytes from an earlier tool result that was
offloaded to keep the conversation small. Copy result_id from the inline
offload marker. Use the returned offset_bytes to continue. A window contains
whole UTF-8 characters. Call this only when the existing preview does not contain
enough information. limit_bytes defaults to %d body bytes, the maximum per call.`

type ToolResultStore interface {
	Fetch(ctx context.Context, sessionID identity.SessionID, id transcript.ToolResultID) (body string, found bool, err error)
}

type toolResultReadArgs struct {
	ResultID    string `json:"result_id" jsonschema:"minLength=2,maxLength=64,pattern=^[A-Z2-7]+$" jsonschema_description:"Offloaded result identifier copied exactly from the inline marker."`
	OffsetBytes int    `json:"offset_bytes,omitzero" jsonschema:"minimum=0" jsonschema_description:"Zero-based byte offset at which to start reading. Defaults to 0."`
	LimitBytes  *int   `json:"limit_bytes,omitzero" jsonschema:"minimum=1" jsonschema_description:"Maximum UTF-8 bytes of the stored result to return."`
}

func (toolResultReadArgs) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"limit_bytes": {Maximum: new(float64(maxToolResultWindowBytes))},
	}}
}

type toolResultReader struct {
	store ToolResultStore
}

func NewToolResultReader(store ToolResultStore) (toolcontract.Tool, error) {
	if lo.IsNil(store) {
		return nil, fmt.Errorf("%s: Tool-result store is required", builtincontract.ReadToolResult)
	}
	return toolcontract.NewFunc[toolResultReadArgs, string](
		toolcontract.FuncConfig{Name: string(builtincontract.ReadToolResult), Description: fmt.Sprintf(toolResultDescription, maxToolResultWindowBytes)},
		(&toolResultReader{store: store}).read,
	)
}

func (t *toolResultReader) read(ctx context.Context, a toolResultReadArgs) (string, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return "", pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: no active session", builtincontract.ReadToolResult))
	}
	id, err := transcript.ParseToolResultID(a.ResultID)
	if err != nil {
		return "", pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: result_id must be the uppercase base32 value from an offloaded-result marker: %w", builtincontract.ReadToolResult, err))
	}
	body, found, err := t.store.Fetch(ctx, sessionID, id)
	if err != nil {
		return "", pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.ReadToolResult, err))
	}
	if !found {
		return "", pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: no stored tool result with result_id %s", builtincontract.ReadToolResult, a.ResultID))
	}

	start := min(a.OffsetBytes, len(body))
	for start < len(body) && !utf8.RuneStart(body[start]) {
		start++
	}
	limit := lo.FromPtrOr(a.LimitBytes, maxToolResultWindowBytes)
	end := start + min(limit, len(body)-start)
	for start < end && end < len(body) && !utf8.RuneStart(body[end]) {
		end--
	}
	if end == start && start < len(body) {
		_, size := utf8.DecodeRuneInString(body[start:])
		return "", pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: limit_bytes must be at least %d to read the next character at byte %d", builtincontract.ReadToolResult, size, start))
	}
	header := fmt.Sprintf("[tool result %s — %d bytes total, showing bytes %d–%d]\n", a.ResultID, len(body), start, end)
	if end < len(body) {
		header += fmt.Sprintf("[%d bytes remain; call again with {\"result_id\":%q,\"offset_bytes\":%d} for the next window]\n", len(body)-end, a.ResultID, end)
	}
	return header + body[start:end], nil
}
