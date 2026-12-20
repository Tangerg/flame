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
	inner      models.ProviderRegistry
	credential provider.EnvironmentCredential
}

func WithEnvironmentCredential(inner models.ProviderRegistry, credential provider.EnvironmentCredential) models.ProviderRegistry {
	if !credential.Present() {
		return inner
	}
	return &environmentRegistry{inner: inner, credential: credential}
}

func (e *environmentRegistry) addressed(entry provider.Provider, id string) (provider.Provider, error) {
	if entry.ID() != id {
		return provider.Provider{}, fmt.Errorf("%w: got %q for %q", errRegistryIdentityMismatch, entry.ID(), id)
	}
	return e.credential.Apply(entry), nil
}

func (e *environmentRegistry) Get(ctx context.Context, id string) (provider.Provider, bool, error) {
	entry, found, err := e.inner.Get(ctx, id)
	if err != nil {
		return provider.Provider{}, false, err
	}
	if !found {
		if id == e.credential.ID() {
			return e.credential.DefaultProvider(), true, nil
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
		if entry.ID() == e.credential.ID() {
			stored[i] = e.credential.Apply(entry)
			return stored, nil
		}
	}
	return append(stored, e.credential.DefaultProvider()), nil
}

func (e *environmentRegistry) Update(ctx context.Context, id string, patch provider.Patch, validate func(provider.Provider) error) (provider.Provider, error) {
	if e.credential.ID() == id && patch.BaseURL.Empty() {
		if base, present := e.credential.DefaultProvider().BaseURL(); present {
			_, exists, err := e.inner.Get(ctx, id)
			if err != nil {
				return provider.Provider{}, err
			}
			if !exists {
				patch.BaseURL = provider.Set(base)
			}
		}
	}
	entry, err := e.inner.Update(ctx, id, patch, validate)
	if err != nil {
		return provider.Provider{}, err
	}
	return e.addressed(entry, id)
}
