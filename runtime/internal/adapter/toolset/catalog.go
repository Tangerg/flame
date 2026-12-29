package toolset

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// Catalog lists what a new root Run in the workspace is offered, and the Tools
// that the user keeps from it.
func (r *Resolver) Catalog(ctx context.Context, sessionID identity.SessionID, root session.Workspace) (_ []tool.Tool, err error) {
	current, err := r.resolve(executionctx.WithSessionScope(ctx, sessionID, root), tool.GroupRoot, nil, nil)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, current.close()) }()
	offered, err := describeCatalog(slices.Concat(current.visible, current.deferred))
	if err != nil {
		return nil, err
	}
	for index := range offered {
		offered[index].Enabled = true
	}
	disabled, err := describeCatalog(current.disabled)
	if err != nil {
		return nil, err
	}
	catalog := append(offered, disabled...)
	refs := make([]tool.Ref, len(catalog))
	for index, listed := range catalog {
		refs[index] = listed.Identity.Ref
	}
	// A Tool that is turned off takes no name from one that a model can call.
	names := tool.Names(refs)
	for index := len(offered); index < len(catalog); index++ {
		catalog[index].Name = names[catalog[index].Identity.Ref]
	}
	return catalog, nil
}

func describeCatalog(tools []toolcontract.Tool) ([]tool.Tool, error) {
	described := make([]tool.Tool, len(tools))
	for index, executable := range tools {
		toolIdentity, err := Identify(executable)
		if err != nil {
			return nil, err
		}
		described[index] = tool.Tool{Definition: executable.Definition(), Identity: toolIdentity}
	}
	return described, nil
}

func (r *Resolver) InvokeDiagnostic(ctx context.Context, root session.Workspace, ref tool.Ref, arguments tool.Arguments) (_ tool.Result, err error) {
	name, _ := ref.BuiltIn()
	direct, release, err := r.openDiagnostic(root, name)
	if err != nil {
		return tool.Result{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	binding, err := toolcontract.Bind(toolcontract.Wrap(direct, r.telemetry.Call))
	if err != nil {
		return tool.Result{}, fmt.Errorf("toolset: bind direct tool %q: %w", name, err)
	}
	proposed, err := binding.Contract().Prepare(toolcontract.Request{Name: string(name), Arguments: arguments.Canonical()}, toolcontract.Admission{})
	if err != nil {
		return tool.Result{}, fmt.Errorf("%w: direct tool %q: %w", tool.ErrInvalidArguments, name, err)
	}
	normalized, err := normalizeDirectArguments(root.Path(), name, proposed)
	if err != nil {
		return tool.Result{}, err
	}
	invocation, err := binding.Contract().Prepare(toolcontract.Request{Name: string(name), Arguments: normalized}, toolcontract.Admission{})
	if err != nil {
		return tool.Result{}, fmt.Errorf("toolset: prepare direct tool %q: %w", name, err)
	}
	result, err := binding.Call(ctx, invocation)
	if err != nil {
		return tool.Result{}, err
	}
	return tool.ParseResult(result.Output.Details)
}
