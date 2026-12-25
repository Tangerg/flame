package models

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
)

type ProviderRegistry interface {
	// List leaves out the providers that Flame holds nothing for.
	List(ctx context.Context) ([]provider.Provider, error)
	Get(ctx context.Context, id string) (provider.Provider, error)
	Update(ctx context.Context, id string, change func(provider.Provider) (provider.Provider, error)) (provider.Provider, error)
}
