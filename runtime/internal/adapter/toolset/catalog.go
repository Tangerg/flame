package toolset

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"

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
	defer func() { err = errors.Join(err, current.Close()) }()
	catalog := make([]tool.Tool, 0, len(current.Visible)+len(current.Deferred)+len(current.disabled))
	list := func(tools []*Offer, enabled bool) {
		for _, offered := range tools {
			catalog = append(catalog, tool.Tool{Definition: offered.Definition(), Identity: offered.Identity, Enabled: enabled})
		}
	}
	list(current.Visible, true)
	list(current.Deferred, true)
	if len(current.disabled) == 0 {
		return catalog, nil
	}
	enabled := len(catalog)
	list(current.disabled, false)
	refs := make([]tool.Ref, len(catalog))
	for index, listed := range catalog {
		refs[index] = listed.Identity.Ref
	}
	// A Tool that is turned off takes no name from one that a model can call.
	names := tool.Names(refs)
	for index := enabled; index < len(catalog); index++ {
		catalog[index].Name = names[catalog[index].Identity.Ref]
	}
	return catalog, nil
}

func (r *Resolver) InvokeDiagnostic(ctx context.Context, root session.Workspace, ref tool.Ref, arguments tool.Arguments) (_ jsontext.Value, err error) {
	name, _ := ref.BuiltIn()
	direct, release, err := r.openDiagnostic(root, name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, release()) }()
	binding, err := toolcontract.Bind(toolcontract.Wrap(direct, r.telemetry.Call))
	if err != nil {
		return nil, fmt.Errorf("toolset: bind direct tool %q: %w", name, err)
	}
	proposed, err := binding.Contract().Prepare(toolcontract.Request{Name: string(name), Arguments: arguments.Canonical()}, toolcontract.Admission{})
	if err != nil {
		return nil, fmt.Errorf("%w: direct tool %q: %w", tool.ErrInvalidArguments, name, err)
	}
	normalized, err := normalizeDirectArguments(root.Path(), name, proposed)
	if err != nil {
		return nil, err
	}
	invocation, err := binding.Contract().Prepare(toolcontract.Request{Name: string(name), Arguments: normalized}, toolcontract.Admission{})
	if err != nil {
		return nil, fmt.Errorf("toolset: prepare direct tool %q: %w", name, err)
	}
	result, err := binding.Call(ctx, invocation)
	if err != nil {
		return nil, err
	}
	if len(result.Output.Details) == 0 {
		return nil, fmt.Errorf("toolset: diagnostic %q returned no structured output", name)
	}
	return jsontext.Value(result.Output.Details), nil
}
