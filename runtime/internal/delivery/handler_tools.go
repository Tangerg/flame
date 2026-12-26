package delivery

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/tools"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ListTools(ctx context.Context, in protocol.ListToolsRequest) (*protocol.Page[protocol.Tool], error) {
	id, err := optionalSessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	if !id.IsZero() {
		view, err := s.sessions.Info(ctx, id)
		if err != nil {
			return nil, wireSessionErr(err)
		}
		workspaceID := view.Session.Workspace().ID()
		if in.WorkspaceID != "" && in.WorkspaceID != workspaceID {
			return nil, protocol.ErrInvalidParams
		}
		in.WorkspaceID = workspaceID
	}
	bound, err := s.workspaceDiscovery.Require(ctx, in.WorkspaceID)
	if err != nil {
		return nil, workspaceTargetError(err, protocol.ErrNotFound)
	}
	catalog, err := s.tools.List(ctx, id, bound.Path())
	if err != nil {
		return nil, workspaceTargetError(err, protocol.ErrNotFound)
	}
	rows := make([]protocol.Tool, 0, len(catalog))
	for _, t := range catalog {
		safety := toolSafeties.mustWire(t.Reference.SafetyClass())
		if t.Reference.Kind() == tool.MCPKind {
			safety = protocol.ToolExternal
		}
		rows = append(rows, protocol.Tool{
			Identity: presentToolID(t.Reference, t.Authority), Name: t.Name, Title: t.Title, Description: t.Description,
			Input: jsontext.Value(t.InputSchema.JSON()), Output: jsontext.Value(t.OutputSchema.JSON()),
			Safety: safety, Diagnostic: t.Reference.Diagnostic(), Enabled: t.Enabled,
			MatchFields: []protocol.MatchField{protocol.MatchField(t.Reference.MatchField())},
		})
	}
	return catalogPage(ctx, s, rows, ToolsList, in.PageQuery, []string{bound.ID(), in.SessionID}, func(t protocol.Tool) string { return t.Name })
}

func (s *Handler) commitToolSwitch(ctx context.Context, in protocol.ToolSwitch, outcome atomicOutcome) error {
	ref, authority, err := identifyTool(in.Tool)
	if err != nil {
		return err
	}
	err = s.tools.SetEnabled(ctx, ref, authority, in.Enabled, atomicReply(outcome.complete, func(struct{}) ([]byte, error) {
		return encodeAtomicResult(outcome.method, &in)
	}))
	if errors.Is(err, tools.ErrNotOffered) {
		return protocol.ErrSourceChanged
	}
	return err
}

var toolSafeties = wireVocabulary[tool.SafetyClass, protocol.ToolSafety]{
	{tool.SafetyClassSafe, protocol.ToolRead}, {tool.SafetyClassWrite, protocol.ToolEdit}, {tool.SafetyClassExec, protocol.ToolExec}, {tool.SafetyClassNetwork, protocol.ToolNetwork},
}

func (s *Handler) InspectTool(ctx context.Context, in protocol.InspectToolRequest) (*protocol.Diagnostic, error) {
	ref, _, err := identifyTool(in.Tool)
	if err != nil {
		return nil, err
	}
	if in.WorkspaceID == "" {
		return nil, protocol.ErrInvalidParams
	}
	bound, err := s.sessionWorkspace(ctx, in.WorkspaceID, false)
	if err != nil {
		return nil, err
	}
	args, err := tool.ParseArguments(string(in.Arguments))
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	result, err := s.tools.Invoke(ctx, bound.Path(), ref, args)
	switch {
	case errors.Is(err, tools.ErrDiagnosticForbidden):
		return nil, protocol.ErrDiagnosticForbidden
	case errors.Is(err, tool.ErrInvalidArguments):
		return nil, protocol.InvalidParameters(err)
	case err != nil:
		return nil, wireWorkspaceError(err)
	}
	return &protocol.Diagnostic{Tool: in.Tool, Output: jsontext.Value(result.Canonical()), ObservedAt: time.Now().UTC()}, nil
}
