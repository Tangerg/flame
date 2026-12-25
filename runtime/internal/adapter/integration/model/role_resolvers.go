package model

import (
	"context"
	"errors"
	"fmt"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/samber/lo"
)

type roleSource interface {
	Load(context.Context) (flamemodel.Selection, bool, error)
}

type ChatModelResolver interface {
	ResolveChat(context.Context, flamemodel.Selection) (ResolvedChat, error)
	RestoreChat(context.Context, flamemodel.Selection, *ProviderCapture) (ResolvedChat, error)
}

type RoleEmbedder struct {
	resolver *EmbeddingResolver
	role     roleSource
}

func NewRoleEmbedder(resolver *EmbeddingResolver, role roleSource) (*RoleEmbedder, error) {
	if resolver == nil {
		return nil, errors.New("model: embedding resolver is required")
	}
	if lo.IsNil(role) {
		return nil, errors.New("model: embedding role source is required")
	}
	return &RoleEmbedder{resolver: resolver, role: role}, nil
}

func (r *RoleEmbedder) Resolve(ctx context.Context) (*Embedder, bool, error) {
	role, _, err := r.role.Load(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("model: read embedding role: %w", err)
	}
	if !role.Configured() {
		return nil, false, nil
	}
	embedder, err := r.resolver.Resolve(ctx, role)
	return embedder, err == nil, err
}
