package model

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
)

var errRegistryIdentityMismatch = errors.New("model: stored provider identity does not match lookup identity")

type environmentRegistry struct {
	inner    models.ProviderRegistry
	fallback provider.Provider
}

func WithEnvironmentProvider(inner models.ProviderRegistry, fallback provider.Provider) models.ProviderRegistry {
	if _, present := fallback.Credential(); !present {
		return inner
	}
	return &environmentRegistry{inner: inner, fallback: fallback}
}

func (e *environmentRegistry) overlay(entry provider.Provider) provider.Provider {
	if entry.ID() == e.fallback.ID() {
		key, _ := e.fallback.APIKey()
		return entry.WithEnvironmentFallback(key)
	}
	return entry
}

func (e *environmentRegistry) addressed(entry provider.Provider, id string) (provider.Provider, error) {
	if entry.ID() != id {
		return provider.Provider{}, fmt.Errorf("%w: got %q for %q", errRegistryIdentityMismatch, entry.ID(), id)
	}
	return e.overlay(entry), nil
}

func (e *environmentRegistry) Get(ctx context.Context, id string) (provider.Provider, bool, error) {
	entry, found, err := e.inner.Get(ctx, id)
	if err != nil {
		return provider.Provider{}, false, err
	}
	if !found {
		if id == e.fallback.ID() {
			return e.fallback, true, nil
		}
		return provider.Provider{}, false, nil
	}
	resolved, err := e.addressed(entry, id)
	return resolved, err == nil, err
}

func (e *environmentRegistry) List(ctx context.Context) ([]provider.Provider, error) {
	stored, err := e.inner.List(ctx)
	if err != nil {
		return nil, err
	}
	for i, entry := range stored {
		if entry.ID() == e.fallback.ID() {
			stored[i] = e.overlay(entry)
			return stored, nil
		}
	}
	return append(stored, e.fallback), nil
}

func (e *environmentRegistry) Update(ctx context.Context, id string, patch provider.Patch, validate func(provider.Provider) error) (provider.Provider, error) {
	entry, err := e.inner.Update(ctx, id, patch, validate)
	if err != nil {
		return provider.Provider{}, err
	}
	return e.addressed(entry, id)
}
