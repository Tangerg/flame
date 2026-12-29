package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
)

type ProviderStore struct {
	db       *database
	registry secret.Registry
}

func (p *ProviderStore) scanProvider(row scanRow) (provider.Provider, error) {
	var (
		id, revision   string
		enabled        bool
		rawAPIKey, ref sql.NullString
		rawBaseURL     sql.NullString
	)
	if err := row.Scan(&id, &rawAPIKey, &ref, &rawBaseURL, &enabled, &revision); err != nil {
		return provider.Provider{}, err
	}
	var (
		key     provider.APIKey
		baseURL provider.BaseURL
		err     error
	)
	if ref.Valid {
		key = provider.ManagedKey(p.registry, ref.String)
	} else if rawAPIKey.Valid {
		key, err = provider.NewAPIKey(rawAPIKey.String)
		if err != nil {
			return provider.Provider{}, fmt.Errorf("decode credential: %w", err)
		}
	}
	if rawBaseURL.Valid {
		baseURL, err = provider.NewBaseURL(rawBaseURL.String)
		if err != nil {
			return provider.Provider{}, fmt.Errorf("decode base URL: %w", err)
		}
	}
	entry, err := provider.Restore(id, provider.NewConnection(baseURL, key), enabled, revision)
	if err != nil {
		return provider.Provider{}, fmt.Errorf("decode provider: %w", err)
	}
	return entry, nil
}

func (p *ProviderStore) List(ctx context.Context) ([]provider.Provider, error) {
	return scopedValue(ctx, p.db.read, func(ctx context.Context) ([]provider.Provider, error) {
		rows, err := p.db.connection(ctx).QueryContext(ctx, `SELECT id, api_key, credential_ref, base_url, enabled, revision FROM providers ORDER BY id`)
		if err != nil {
			return nil, fmt.Errorf("persistence: list providers: %w", err)
		}
		defer rows.Close()
		var out []provider.Provider
		for rows.Next() {
			entry, scanErr := p.scanProvider(rows)
			if scanErr != nil {
				return nil, fmt.Errorf("persistence: scan provider: %w", scanErr)
			}
			out = append(out, entry)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("persistence: list providers: %w", err)
		}
		return out, nil
	})
}

func (p *ProviderStore) Get(ctx context.Context, id string) (provider.Provider, error) {
	return scopedValue(ctx, p.db.read, func(ctx context.Context) (provider.Provider, error) {
		entry, err := p.scanProvider(p.db.connection(ctx).QueryRowContext(ctx, `SELECT id, api_key, credential_ref, base_url, enabled, revision FROM providers WHERE id = ?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return provider.New(id)
		}
		if err != nil {
			return provider.Provider{}, fmt.Errorf("persistence: get provider: %w", err)
		}
		return entry, nil
	})
}

func connectionColumns(saved provider.Connection) (apiKey, ref, baseURL any) {
	if key := saved.APIKey(); key.Present() {
		value := key.Stored()
		if value.ReferenceID() != "" {
			ref = value.ReferenceID()
		} else {
			apiKey = value.Literal()
		}
	}
	if endpoint := saved.BaseURL(); endpoint.Present() {
		baseURL = endpoint.String()
	}
	return apiKey, ref, baseURL
}

func (p *ProviderStore) Update(ctx context.Context, id string, change func(provider.Provider) (provider.Provider, error)) (provider.Provider, error) {
	return scopedValue(ctx, p.db.write, func(ctx context.Context) (provider.Provider, error) {
		current, err := p.Get(ctx, id)
		if err != nil {
			return provider.Provider{}, err
		}
		updated, err := change(current)
		if err != nil {
			return provider.Provider{}, err
		}
		apiKey, ref, baseURL := connectionColumns(updated.Saved())
		stored, err := p.scanProvider(p.db.connection(ctx).QueryRowContext(ctx, `INSERT INTO providers (id, api_key, credential_ref, base_url, enabled) VALUES (?, ?, ?, ?, ?)
 ON CONFLICT(id) DO UPDATE SET
 api_key=excluded.api_key, credential_ref=excluded.credential_ref, base_url=excluded.base_url, enabled=excluded.enabled, revision=excluded.revision
 RETURNING id, api_key, credential_ref, base_url, enabled, revision`, updated.ID(), apiKey, ref, baseURL, updated.Enabled()))
		if err != nil {
			return provider.Provider{}, fmt.Errorf("persistence: update provider: %w", err)
		}
		return stored, nil
	})
}
