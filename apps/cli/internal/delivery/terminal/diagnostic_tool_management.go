package terminal

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
)

type diagnosticScreens struct {
	screenHost
	service DiagnosticTools
}

func (d *diagnosticScreens) ShowDiagnosticTools() {
	d.reader.show(&readerQuery{status: "loading diagnostic tools", read: func(ctx context.Context) (readerDocument, error) {
		tools, err := d.service.ListDiagnosticTools(ctx)
		if err != nil {
			return readerDocument{}, err
		}
		return diagnosticToolsDocument(tools), nil
	}})
}

func diagnosticToolsDocument(tools []workspace.DiagnosticToolDescriptor) readerDocument {
	if len(tools) == 0 {
		return paragraphDocument("Diagnostic tools", "none available", []string{"No direct read-only diagnostics are available."})
	}
	sections := make([]toolSection, 0, len(tools)*2)
	for _, tool := range tools {
		description := strings.TrimSpace(tool.Description)
		if description == "" {
			description = "No description provided."
		}
		sections = append(sections,
			toolSection{Title: tool.Name + " · safe", Style: toolSectionParagraph, Text: description},
			jsonSection(argumentsSection, prettyJSON(tool.Schema)),
		)
	}
	return readerDocument{Title: "Diagnostic tools", Detail: fmt.Sprintf("%d read-only tools", len(tools)), Sections: sections}
}

func (d *diagnosticScreens) InvokeDiagnosticTool(argument string) error {
	identity, arguments, err := parseDiagnosticToolInvocation(argument)
	if err != nil {
		return err
	}
	workspacePath := d.session.current.Workspace.Path
	d.status.note("invoking diagnostic tool " + identity)
	started := d.tasks.session(diagnosticToolOperation,
		func(ctx context.Context) (diagnosticInvocationResult, error) {
			tools, err := d.service.ListDiagnosticTools(ctx)
			if err != nil {
				return diagnosticInvocationResult{}, err
			}
			tool, err := resolveDiagnosticTool(tools, identity)
			if err != nil {
				return diagnosticInvocationResult{}, err
			}
			result, err := d.service.InvokeDiagnosticTool(ctx, workspace.DiagnosticToolInvocation{
				Tool: tool, Arguments: arguments, Workspace: workspacePath,
			})
			return diagnosticInvocationResult{tool: tool, result: result}, err
		},
		func(invocation diagnosticInvocationResult, err error) {
			if err != nil {
				d.message("invoke diagnostic tool failed: " + err.Error())
				return
			}
			d.reader.open(nil, readerDocument{
				Title: "Diagnostic · " + invocation.tool.Name, Detail: workspacePath,
				Sections: []toolSection{jsonSection(resultSection, prettyJSON(invocation.result.JSON))},
			})
			d.status.note("diagnostic complete · " + invocation.tool.Name)
		},
	)
	if !started {
		return diagnosticToolOperation.busy()
	}
	return nil
}

type diagnosticInvocationResult struct {
	tool   workspace.DiagnosticToolDescriptor
	result workspace.DiagnosticToolResult
}

func parseDiagnosticToolInvocation(argument string) (string, jsontext.Value, error) {
	identity, raw, ok := splitCommandArgument(argument)
	if !ok {
		return "", nil, errors.New("usage: /tool-invoke <name> [json-object]")
	}
	arguments, err := workspace.ParseDiagnosticToolArguments(raw)
	if err != nil {
		return "", nil, fmt.Errorf("usage: /tool-invoke <name> [json-object]: %w", err)
	}
	return identity, arguments, nil
}

func resolveDiagnosticTool(tools []workspace.DiagnosticToolDescriptor, identity string) (workspace.DiagnosticToolDescriptor, error) {
	tool, err := resolveByName(tools, identity, "diagnostic tool", func(tool workspace.DiagnosticToolDescriptor) string { return tool.Name })
	if err != nil {
		return workspace.DiagnosticToolDescriptor{}, err
	}
	return tool.Clone(), nil
}
