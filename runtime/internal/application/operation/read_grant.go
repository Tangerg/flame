package operation

import (
	"context"
	"iter"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

// A non-nil grant is a restricted principal, including when no roots are
// visible. A reader never inherits the local owner's content or delegation.
type ReadGrant struct {
	roots []session.Workspace
	scope string
}

func NewReadGrant(roots []session.Workspace) *ReadGrant {
	scope := "reader"
	for _, root := range roots {
		scope = scopedIdentity(scope, root.ID())
	}
	return &ReadGrant{roots: slices.Clone(roots), scope: scope}
}

func (g *ReadGrant) Roots() iter.Seq[session.Workspace] {
	return slices.Values(g.roots)
}

type readGrantKey struct{}

func (g *ReadGrant) Bind(ctx context.Context) context.Context {
	return context.WithValue(ctx, readGrantKey{}, g)
}

func GrantFrom(ctx context.Context) *ReadGrant {
	g, _ := ctx.Value(readGrantKey{}).(*ReadGrant)
	return g
}
