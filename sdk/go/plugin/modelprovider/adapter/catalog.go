// Package adapter serves an installed set of Scope models over the model-provider contract.
package adapter

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
)

// Client supplies the validated connection and guarded transport for a single provider.
type Client struct {
	modelprovider.Connection
	HTTPClient *http.Client
}

type BuildChat func(context.Context, Client, chat.Options) (chat.Streamer, error)
type BuildEmbedding func(context.Context, Client) (embedding.Model, error)

type Definition struct {
	Profile   modelprovider.Profile
	Chat      BuildChat
	Embedding BuildEmbedding
	// KeyPrefixes restricts credentials to the issuer's accepted key types.
	KeyPrefixes []string
	// Discover overrides endpoint discovery when the provider needs a local deployment map.
	Discover func(context.Context, Client) ([]string, error)
	// Verify must prove access using this connection. A nil probe never sends a request.
	Verify func(context.Context, Client) error
	// ToolMedia reports whether the protocol carries media in the results of Tools
	// to a model. Without it pictures follow the results as input.
	ToolMedia func(model string) bool
}

func (d Definition) WithEmbedding(defaultModel string, build BuildEmbedding) Definition {
	d.Profile.Embedding = &modelprovider.EmbeddingProfile{DefaultModel: defaultModel}
	d.Embedding = build
	return d
}

type Catalog struct{ definitions map[string]Definition }

func NewCatalog(definitions ...Definition) (Catalog, error) {
	if len(definitions) == 0 {
		return Catalog{}, errors.New("model provider: empty catalog")
	}
	result := Catalog{definitions: make(map[string]Definition, len(definitions))}
	for _, d := range definitions {
		id := d.Profile.ID
		if err := d.Profile.Validate(); err != nil {
			return Catalog{}, fmt.Errorf("model provider: %s: %w", id, err)
		}
		if _, found := result.definitions[id]; found {
			return Catalog{}, fmt.Errorf("model provider: repeated definition %q", id)
		}
		if d.Chat == nil || (d.Profile.Embedding == nil) != (d.Embedding == nil) {
			return Catalog{}, fmt.Errorf("model provider: builders do not match profile %q", id)
		}
		if len(d.KeyPrefixes) != 0 && d.Profile.Authentication != modelprovider.KeyRequired {
			return Catalog{}, errors.New("model provider: key prefix requires key authentication")
		}
		for _, prefix := range d.KeyPrefixes {
			if prefix == "" || strings.TrimSpace(prefix) != prefix {
				return Catalog{}, fmt.Errorf("model provider: invalid key prefix for %q", id)
			}
		}
		if d.Discover != nil && d.Profile.ModelSource != modelprovider.EndpointModels {
			return Catalog{}, fmt.Errorf("model provider: bundled models cannot override discovery for %q", id)
		}
		d.Profile = d.Profile.Clone()
		d.KeyPrefixes = slices.Clone(d.KeyPrefixes)
		result.definitions[id] = d
	}
	return result, nil
}

func (c Catalog) IDs() []string {
	ids := make([]string, 0, len(c.definitions))
	for id := range c.definitions {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (c Catalog) published(ids []string) []modelprovider.Profile {
	result := make([]modelprovider.Profile, 0, min(len(ids), len(c.definitions)))
	for _, id := range c.IDs() {
		if slices.Contains(ids, id) {
			d := c.definitions[id]
			result = append(result, d.Profile.Clone())
		}
	}
	return result
}

var errWrongKeyType = errors.New("model provider: incompatible credential type")

func (c Catalog) client(connection modelprovider.Connection) (Definition, Client, error) {
	d, ok := c.definitions[connection.Provider]
	if !ok {
		return Definition{}, Client{}, errors.New("model provider: unsupported provider")
	}
	p := d.Profile
	if err := p.Admit(connection); err != nil {
		return Definition{}, Client{}, err
	}
	if len(d.KeyPrefixes) != 0 && !slices.ContainsFunc(d.KeyPrefixes, func(prefix string) bool {
		return len(connection.APIKey) > len(prefix) && strings.HasPrefix(connection.APIKey, prefix)
	}) {
		return Definition{}, Client{}, errWrongKeyType
	}
	if p.Endpoint.FixedURL != "" {
		connection.BaseURL = p.Endpoint.FixedURL
	}
	return d, Client{Connection: connection, HTTPClient: newModelHTTPClient(p.Endpoint.FixedURL != "")}, nil
}

type inputTokenCounter interface {
	CountInputTokens(context.Context, *chat.Request) (int64, error)
}

// RemoteModels lists the identities reported by the configured endpoint.
func (c Catalog) RemoteModels(ctx context.Context, connection modelprovider.Connection) ([]string, error) {
	d, client, err := c.client(connection)
	if err != nil {
		return nil, err
	}
	return d.listModels(ctx, client)
}
