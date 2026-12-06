package provider

import flamemodel "github.com/Tangerg/flame/sdk/go/model"

type EnvironmentCredential struct {
	provider flamemodel.ProviderIdentity
	key      APIKey
	endpoint BaseURL
}

func NewEnvironmentCredential(id string, key APIKey, endpoint BaseURL) (EnvironmentCredential, error) {
	identity, err := flamemodel.NewProviderIdentity(id)
	if err != nil {
		return EnvironmentCredential{}, err
	}
	return EnvironmentCredential{provider: identity, key: key, endpoint: endpoint}, nil
}

func (e EnvironmentCredential) Present() bool { return e.key.Present() }

func (e EnvironmentCredential) ID() string { return e.provider.String() }

func (e EnvironmentCredential) DefaultProvider() Provider {
	return Provider{id: e.provider, credential: environmentCredential(e.key), baseURL: e.endpoint}
}

func (e EnvironmentCredential) Apply(p Provider) Provider {
	// An explicit process endpoint binds the key to that destination, even after
	// a user edits the stored endpoint or clears its saved credential.
	if p.id == e.provider && !p.credential.Configured() && (!e.endpoint.Present() || p.baseURL == e.endpoint) {
		p.credential = environmentCredential(e.key)
	}
	return p
}
