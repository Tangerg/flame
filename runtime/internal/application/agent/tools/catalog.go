// Package tools is what a person does with the Tools of the model: list them,
// turn one of a plugin or an MCP server off, and call a read-only one directly.
package tools

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/samber/lo"
)

var (
	ErrDiagnosticForbidden = errors.New("tools: the tool cannot be called directly")
	ErrNotOffered          = errors.New("tools: no source offers this tool now")
)

type source interface {
	Catalog(ctx context.Context, sessionID identity.SessionID, root session.Workspace) ([]tool.Tool, error)
	Offers(offered tool.Identity) bool
	InvokeDiagnostic(ctx context.Context, root session.Workspace, ref tool.Ref, arguments tool.Arguments) (jsontext.Value, error)
}

type switches interface {
	SetEnabled(ctx context.Context, ref tool.Ref, enabled bool) error
}

type Catalog struct {
	source   source
	switches switches
	publish  invalidation.Publish
}

func New(source source, switches switches, publish invalidation.Publish) (*Catalog, error) {
	if lo.IsNil(source) || lo.IsNil(switches) || publish == nil {
		return nil, errors.New("tools: source, switches and invalidations are required")
	}
	return &Catalog{source: source, switches: switches, publish: publish}, nil
}

func (c *Catalog) List(ctx context.Context, sessionID identity.SessionID, root session.Workspace) ([]tool.Tool, error) {
	catalog, err := c.source.Catalog(ctx, sessionID, root)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(catalog, func(first, second tool.Tool) int { return cmp.Compare(first.Name, second.Name) })
	for index, listed := range catalog {
		if err := listed.Validate(); err != nil {
			return nil, fmt.Errorf("tools: the catalog contains an invalid definition: %w", err)
		}
		if index > 0 && listed.Name == catalog[index-1].Name {
			return nil, fmt.Errorf("tools: the catalog repeats name %q", listed.Name)
		}
	}
	return catalog, nil
}

// SetEnabled decides for every Run that starts from now on.
func (c *Catalog) SetEnabled(ctx context.Context, offered tool.Identity, enabled bool, reply operation.Reply[struct{}]) error {
	if !c.source.Offers(offered) {
		return ErrNotOffered
	}
	if err := reply(ctx, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, c.switches.SetEnabled(ctx, offered.Ref, enabled)
	}); err != nil {
		return err
	}
	c.publish.Notify(invalidation.Notice{Resource: invalidation.Tools})
	return nil
}

func (c *Catalog) Invoke(ctx context.Context, root session.Workspace, ref tool.Ref, arguments tool.Arguments) (jsontext.Value, error) {
	if !ref.Diagnostic() {
		return nil, ErrDiagnosticForbidden
	}
	return c.source.InvokeDiagnostic(ctx, root, ref, arguments)
}
