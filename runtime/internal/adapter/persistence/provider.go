package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
)

type ProviderStore struct{ db *database }

func newProviderStore(db *database) *ProviderStore {
	return &ProviderStore{db: db}
}

func scanProvider(row scanRow) (provider.Provider, error) {
	var (
		id, revision string
		enabled      bool
		rawAPIKey    sql.NullString
		rawBaseURL   sql.NullString
	)
	if err := row.Scan(&id, &rawAPIKey, &rawBaseURL, &enabled, &revision); err != nil {
		return provider.Provider{}, err
	}
	var (
		key     provider.APIKey
		baseURL provider.BaseURL
		err     error
	)
	if rawAPIKey.Valid {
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
	entry, err := provider.Restore(id, key, baseURL, enabled, revision)
	if err != nil {
		return provider.Provider{}, fmt.Errorf("decode provider: %w", err)
	}
	return entry, nil
}

func (p *ProviderStore) List(ctx context.Context) ([]provider.Provider, error) {
	return scopedValue(ctx, p.db.read, func(ctx context.Context) ([]provider.Provider, error) {
		rows, err := p.db.connection(ctx).QueryContext(ctx, `SELECT id, api_key, base_url, enabled, revision FROM providers ORDER BY id`)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list providers: %w", err)
		}
		defer rows.Close()
		var out []provider.Provider
		for rows.Next() {
			entry, scanErr := scanProvider(rows)
			if scanErr != nil {
				return nil, fmt.Errorf("sqlite: scan provider: %w", scanErr)
			}
			out = append(out, entry)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: list providers: %w", err)
		}
		return out, nil
	})
}

func (p *ProviderStore) Get(ctx context.Context, id string) (provider.Provider, bool, error) {
	return scopedPair(ctx, p.db.read, func(ctx context.Context) (provider.Provider, bool, error) {
		entry, err := scanProvider(p.db.connection(ctx).QueryRowContext(ctx, `SELECT id, api_key, base_url, enabled, revision FROM providers WHERE id = ?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return provider.Provider{}, false, nil
		}
		if err != nil {
			return provider.Provider{}, false, fmt.Errorf("sqlite: get provider: %w", err)
		}
		return entry, true, nil
	})
}

func storedProviderValues(entry provider.Provider) (apiKey, baseURL any) {
	if key, configured := entry.APIKey(); configured {
		apiKey = key.Reveal()
	}
	if endpoint, present := entry.BaseURL(); present {
		baseURL = endpoint.String()
	}
	return apiKey, baseURL
}

func (p *ProviderStore) Seed(ctx context.Context, entry provider.Provider) error {
	return p.db.write(ctx, func(tx context.Context) error {
		apiKey, baseURL := storedProviderValues(entry)
		_, err := p.db.connection(tx).ExecContext(tx, `INSERT INTO providers (id, api_key, base_url, enabled) VALUES (?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`, entry.ID(), apiKey, baseURL, entry.Enabled())
		if err != nil {
			return fmt.Errorf("sqlite: seed provider: %w", err)
		}
		return nil
	})
}

func (p *ProviderStore) Update(ctx context.Context, id string, patch provider.Patch, validate func(provider.Provider) error) (provider.Provider, error) {
	return scopedValue(ctx, p.db.write, func(tx context.Context) (provider.Provider, error) {
		current, found, err := p.Get(tx, id)
		if err != nil {
			return provider.Provider{}, err
		}
		if !found {
			current, err = provider.New(id)
			if err != nil {
				return provider.Provider{}, err
			}
		}
		updated, err := current.Apply(patch)
		if err != nil {
			return provider.Provider{}, err
		}
		if validate != nil {
			if err := validate(updated); err != nil {
				return provider.Provider{}, err
			}
		}
		apiKey, baseURL := storedProviderValues(updated)
		stored, err := scanProvider(p.db.connection(tx).QueryRowContext(tx, `INSERT INTO providers (id, api_key, base_url, enabled) VALUES (?, ?, ?, ?)
 ON CONFLICT(id) DO UPDATE SET
 api_key=excluded.api_key, base_url=excluded.base_url, enabled=excluded.enabled, revision=excluded.revision
 RETURNING id, api_key, base_url, enabled, revision`, updated.ID(), apiKey, baseURL, updated.Enabled()))
		if err != nil {
			return provider.Provider{}, fmt.Errorf("sqlite: update provider: %w", err)
		}
		return stored, nil
	})
}
