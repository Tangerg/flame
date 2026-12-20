package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/sdk/go/identity"
	"slices"

	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/samber/lo"
)

var ErrDiagnosticForbidden = errors.New("workspace: tool is not registered for diagnostics")

type diagnosticToolRegistry interface {
	List(ctx context.Context, sessionID identity.SessionID, root string, diagnosticOnly bool) ([]domaintool.Tool, error)
	Invoke(ctx context.Context, root string, ref domaintool.Ref, arguments domaintool.Arguments) (domaintool.Result, error)
}

type DiagnosticToolInvocation struct {
	Tool      domaintool.Ref
	Arguments domaintool.Arguments
	CWD       string
}

type DiagnosticTools struct {
	registry diagnosticToolRegistry
	roots    *Scope
}

func NewDiagnosticTools(registry diagnosticToolRegistry, roots *Scope) (*DiagnosticTools, error) {
	if lo.IsNil(registry) || roots == nil {
		return nil, errors.New("workspace: diagnostic tool registry and roots are required")
	}
	return &DiagnosticTools{registry: registry, roots: roots}, nil
}

func (c *DiagnosticTools) List(ctx context.Context, sessionID identity.SessionID, root string, diagnosticOnly bool) ([]domaintool.Tool, error) {
	tools, err := c.registry.List(ctx, sessionID, root, diagnosticOnly)
	if err != nil {
		return nil, err
	}
	for _, candidate := range tools {
		if err := candidate.Validate(); err != nil {
			return nil, fmt.Errorf("workspace: diagnostic tool catalog contains an invalid definition: %w", err)
		}
		if diagnosticOnly && !candidate.Diagnostic {
			return nil, fmt.Errorf("workspace: diagnostic tool %q is not safe for direct invocation", candidate.Name)
		}
	}
	slices.SortFunc(tools, func(first, second domaintool.Tool) int {
		return cmp.Compare(first.Name, second.Name)
	})
	for index := 1; index < len(tools); index++ {
		if tools[index].Name == tools[index-1].Name {
			return nil, fmt.Errorf("workspace: diagnostic tool catalog repeats name %q", tools[index].Name)
		}
	}
	return tools, nil
}

func (c *DiagnosticTools) Invoke(ctx context.Context, in DiagnosticToolInvocation) (domaintool.Result, error) {
	root, err := c.roots.ResolveRoot(in.CWD)
	if err != nil {
		return domaintool.Result{}, err
	}
	return c.registry.Invoke(ctx, root, in.Tool, in.Arguments)
}
