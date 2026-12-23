package toolset

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"

	toolcontract "github.com/Tangerg/scope/core/tool"
	oteltool "github.com/Tangerg/scope/otel/tool"
)

func NewDiagnosticRegistry(resolver *Resolver, files workspace.FileBrowser) (DiagnosticRegistry, error) {
	if resolver == nil {
		return DiagnosticRegistry{}, errors.New("toolset: tool resolver is required")
	}
	telemetry, err := oteltool.NewMiddleware(oteltool.MiddlewareConfig{})
	if err != nil {
		return DiagnosticRegistry{}, fmt.Errorf("toolset: instrument diagnostic tool calls: %w", err)
	}
	return DiagnosticRegistry{resolver: resolver, files: files, telemetry: telemetry}, nil
}

type DiagnosticRegistry struct {
	resolver  *Resolver
	files     workspace.FileBrowser
	telemetry oteltool.Middleware
}

func (r DiagnosticRegistry) List(ctx context.Context, sessionID identity.SessionID, root string, diagnosticOnly bool) (_ []tool.Tool, err error) {
	direct, err := r.openDirectTools(root)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, direct.Close()) }()
	registry, err := diagnosticRegistry(direct.Visible, r.telemetry)
	if err != nil {
		return nil, fmt.Errorf("toolset: bind diagnostic catalog: %w", err)
	}
	out := make([]tool.Tool, 0, len(direct.Visible))
	for _, definition := range registry.Definitions() {
		ref, err := tool.BuiltIn(builtincontract.Name(definition.Name))
		if err != nil {
			return nil, err
		}
		out = append(out, tool.Tool{Definition: definition, Reference: ref, SafetyClass: ref.SafetyClass(), Diagnostic: true})
	}
	if diagnosticOnly {
		return out, nil
	}

	scope := executionctx.WithSessionScope(ctx, sessionID, root)
	// A listing resolves the same names as a Run without capturing a durable
	// discovery command or retaining executable bindings.
	catalog, err := r.resolver.resolve(scope, tool.GroupRoot, resolution{})
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, catalog.close()) }()
	for _, group := range [][]toolcontract.Tool{catalog.visible, catalog.deferred} {
		for _, executable := range group {
			ref, err := Identify(executable)
			if err != nil {
				return nil, err
			}
			definition := executable.Definition()
			if _, builtin := ref.BuiltIn(); builtin {
				if _, registered := registry.Resolve(definition.Name); registered {
					continue
				}
			}
			source, err := SourceFingerprint(executable, ref)
			if err != nil {
				return nil, err
			}
			out = append(out, tool.Tool{Definition: definition, Reference: ref, Authority: source, SafetyClass: ref.SafetyClass()})
		}
	}
	return out, nil
}

func (r DiagnosticRegistry) Invoke(ctx context.Context, root string, ref tool.Ref, arguments tool.Arguments) (_ tool.Result, err error) {
	builtin, ok := ref.BuiltIn()
	if !ok || ref.SafetyClass() != tool.SafetyClassSafe {
		return tool.Result{}, workspaceapp.ErrDiagnosticForbidden
	}
	name := string(builtin)
	direct, err := r.openDirectTools(root)
	if err != nil {
		return tool.Result{}, err
	}
	defer func() { err = errors.Join(err, direct.Close()) }()
	registry, err := diagnosticRegistry(direct.Visible, r.telemetry)
	if err != nil {
		return tool.Result{}, fmt.Errorf("toolset: bind diagnostic catalog: %w", err)
	}
	binding, found := registry.Resolve(name)
	if !found {
		return tool.Result{}, workspaceapp.ErrDiagnosticForbidden
	}
	proposed, prepareErr := binding.Contract().Prepare(toolcontract.Request{Name: name, Arguments: arguments.Canonical()}, toolcontract.Admission{})
	if prepareErr != nil {
		return tool.Result{}, fmt.Errorf("%w: direct tool %q: %w", tool.ErrInvalidArguments, name, prepareErr)
	}
	normalized, err := normalizeDirectArguments(root, name, proposed)
	if err != nil {
		return tool.Result{}, err
	}
	invocation, prepareErr := binding.Contract().Prepare(toolcontract.Request{Name: name, Arguments: normalized}, toolcontract.Admission{})
	if prepareErr != nil {
		return tool.Result{}, fmt.Errorf("toolset: prepare direct tool %q: %w", name, prepareErr)
	}
	output, callErr := binding.Call(ctx, invocation)
	if callErr != nil {
		return tool.Result{}, callErr
	}
	return directResult(output.Output)
}

func diagnosticRegistry(tools []toolcontract.Tool, telemetry oteltool.Middleware) (toolcontract.Registry, error) {
	bindings := make([]toolcontract.Binding, len(tools))
	for index, executable := range tools {
		binding, err := toolcontract.Bind(toolcontract.Wrap(executable, telemetry.Call))
		if err != nil {
			return toolcontract.Registry{}, err
		}
		bindings[index] = binding
	}
	return toolcontract.NewRegistry(bindings...)
}
