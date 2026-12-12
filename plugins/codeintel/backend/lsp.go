package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/plugins/codeintel/internal/analyzer"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type lspInput struct {
	Operation LSPOperation `json:"operation" jsonschema_description:"Use workspace_symbols for a name, document_symbols or diagnostics for a file, or a position lookup for a symbol."`
	Path      string       `json:"path,omitempty" jsonschema_description:"File path, absolute or relative to the workspace root. Required except for workspace_symbols."`
	Line      *int         `json:"line,omitzero" jsonschema:"minimum=1" jsonschema_description:"Symbol line, from 1. Required for definition, references, implementation, hover and call lookups."`
	Character *int         `json:"character,omitzero" jsonschema:"minimum=1" jsonschema_description:"Symbol column, from 1, in UTF-16 code units. Required with line."`
	Query     string       `json:"query,omitempty" jsonschema_description:"Full or partial symbol name. Use only with workspace_symbols."`
}

type lspPosition struct {
	line      int
	character int
}

type lspQuery struct {
	operation   LSPOperation
	path        string
	position    lspPosition
	symbolQuery string
}

type LSPOperation string

const (
	LSPDefinition       LSPOperation = "definition"
	LSPReferences       LSPOperation = "references"
	LSPImplementation   LSPOperation = "implementation"
	LSPHover            LSPOperation = "hover"
	LSPIncomingCalls    LSPOperation = "incoming_calls"
	LSPOutgoingCalls    LSPOperation = "outgoing_calls"
	LSPDocumentSymbols  LSPOperation = "document_symbols"
	LSPWorkspaceSymbols LSPOperation = "workspace_symbols"
	LSPDiagnostics      LSPOperation = "diagnostics"
)

var lspOperations = [...]LSPOperation{
	LSPDefinition, LSPReferences, LSPImplementation, LSPHover, LSPIncomingCalls,
	LSPOutgoingCalls, LSPDocumentSymbols, LSPWorkspaceSymbols, LSPDiagnostics,
}

func (LSPOperation) JSONSchemaEnum() []string {
	values := make([]string, len(lspOperations))
	for index, operation := range lspOperations {
		values[index] = string(operation)
	}
	return values
}

func (l lspInput) normalize() (lspQuery, error) {
	position, hasPosition, err := l.position()
	if err != nil {
		return lspQuery{}, err
	}
	if !slices.Contains(lspOperations[:], l.Operation) {
		return lspQuery{}, fmt.Errorf("lsp: unknown operation %q", l.Operation)
	}
	query := lspQuery{
		operation:   l.Operation,
		path:        l.Path,
		position:    position,
		symbolQuery: l.Query,
	}
	switch l.Operation {
	case LSPDefinition, LSPReferences, LSPImplementation, LSPHover,
		LSPIncomingCalls, LSPOutgoingCalls:
		if strings.TrimSpace(l.Path) == "" {
			return lspQuery{}, fmt.Errorf("lsp %s: path is required", l.Operation)
		}
		if !hasPosition {
			return lspQuery{}, fmt.Errorf("lsp %s: line and character are required", l.Operation)
		}
		if strings.TrimSpace(l.Query) != "" {
			return lspQuery{}, fmt.Errorf("lsp %s: query is not used for position operations", l.Operation)
		}
	case LSPDocumentSymbols, LSPDiagnostics:
		if strings.TrimSpace(l.Path) == "" {
			return lspQuery{}, fmt.Errorf("lsp %s: path is required", l.Operation)
		}
		if hasPosition || strings.TrimSpace(l.Query) != "" {
			return lspQuery{}, fmt.Errorf("lsp %s: only path is accepted", l.Operation)
		}
	case LSPWorkspaceSymbols:
		if strings.TrimSpace(l.Query) == "" {
			return lspQuery{}, fmt.Errorf("lsp %s: query is required", l.Operation)
		}
		if strings.TrimSpace(l.Path) != "" || hasPosition {
			return lspQuery{}, fmt.Errorf("lsp %s: only query is accepted", l.Operation)
		}
	}
	return query, nil
}

func (l lspInput) position() (lspPosition, bool, error) {
	switch {
	case l.Line == nil && l.Character == nil:
		return lspPosition{}, false, nil
	case l.Line == nil || l.Character == nil:
		return lspPosition{}, false, errors.New("lsp: line and character must be provided together")
	case *l.Line < 1 || *l.Character < 1:
		return lspPosition{}, false, errors.New("lsp: line and character must both be at least 1")
	default:
		return lspPosition{line: *l.Line, character: *l.Character}, true, nil
	}
}

const lspDescription = "Find a symbol's definition, references, implementations and callers, or inspect file diagnostics.\n\n" +
	"`definition`, `references`, `implementation`, `hover`, `incoming_calls` (callers) and `outgoing_calls` (callees) take path, line and character. `document_symbols` and `diagnostics` take path. `workspace_symbols` takes query.\n\n" +
	"Positions start at 1, and character counts UTF-16 code units; results use path:line:character. Go and TypeScript are supported by default. Use grep for plain-text search."

type lspRunner struct {
	analyzer *analyzer.Analyzer
}

func newQuery(ci *analyzer.Analyzer) (toolcontract.Tool, error) {
	t := &lspRunner{analyzer: ci}
	return pluginsdk.NewTool[lspInput, string](
		pluginsdk.ToolConfig{Name: "lsp", Title: "Look up code symbols and diagnostics", Description: lspDescription, Effect: toolcontract.EffectSafe},
		func(ctx context.Context, input lspInput) (string, error) {
			result, err := t.query(ctx, input)
			return result, pluginsdk.DefiniteToolFailure(err)
		},
	)
}

func (l *lspRunner) query(ctx context.Context, in lspInput) (string, error) {
	query, err := in.normalize()
	if err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	captured, err := pluginsdk.ToolContextFromContext(ctx)
	if err != nil {
		return "", err
	}
	root := captured.CWD
	switch query.operation {
	case LSPDefinition:
		return l.analyzer.Definition(ctx, root, query.path, query.position.line, query.position.character)
	case LSPReferences:
		return l.analyzer.References(ctx, root, query.path, query.position.line, query.position.character)
	case LSPImplementation:
		return l.analyzer.Implementation(ctx, root, query.path, query.position.line, query.position.character)
	case LSPHover:
		return l.analyzer.Hover(ctx, root, query.path, query.position.line, query.position.character)
	case LSPIncomingCalls:
		return l.analyzer.IncomingCalls(ctx, root, query.path, query.position.line, query.position.character)
	case LSPOutgoingCalls:
		return l.analyzer.OutgoingCalls(ctx, root, query.path, query.position.line, query.position.character)
	case LSPDocumentSymbols:
		return l.analyzer.DocumentSymbols(ctx, root, query.path)
	case LSPDiagnostics:
		return l.analyzer.Diagnostics(ctx, root, query.path)
	case LSPWorkspaceSymbols:
		return l.analyzer.WorkspaceSymbols(ctx, root, query.symbolQuery)
	default:
		return "", fmt.Errorf("lsp: unknown operation %q", query.operation)
	}
}
