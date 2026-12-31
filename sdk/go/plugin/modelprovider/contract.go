package modelprovider

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/Tangerg/scope/httpguard"
	"github.com/Tangerg/scope/models/catalog"
)

const Reference = extension.ModelProviderContract

type Authentication string

const (
	KeyRequired Authentication = "keyRequired"
	KeyOptional Authentication = "keyOptional"
)

func (Authentication) JSONSchemaEnum() []string {
	return []string{string(KeyRequired), string(KeyOptional)}
}

type ModelSource string

const (
	BundledModels  ModelSource = "bundled"
	EndpointModels ModelSource = "endpoint"
)

func (ModelSource) JSONSchemaEnum() []string {
	return []string{string(BundledModels), string(EndpointModels)}
}

type EmbeddingProfile struct {
	DefaultModel string `json:"defaultModel,omitempty"`
}

// ProfilesRequest selects the provider roles held by this installation.
// Return each known requested provider once, in any order. The declaration
// belongs to the plugin release. Endpoint discovery uses RemoteModelsMethod.
type ProfilesRequest struct {
	Providers []string `json:"providers"`
}

var (
	ErrKeyRequired      = errors.New("model provider: an API key is required")
	ErrEndpointRequired = errors.New("model provider: a base URL is required")
)

type Profile struct {
	InteractiveOnly  bool                      `json:"interactiveOnly,omitzero"`
	CatalogOnly      bool                      `json:"catalogOnly,omitzero"`
	ID               string                    `json:"id"`
	Authentication   Authentication            `json:"authentication"`
	Endpoint         flamemodel.EndpointPolicy `json:"endpoint,omitzero"`
	EndpointRequired bool                      `json:"endpointRequired"`
	ModelSource      ModelSource               `json:"modelSource"`
	DefaultModel     string                    `json:"defaultModel,omitempty"`
	TokenCounting    bool                      `json:"tokenCounting"`
	Embedding        *EmbeddingProfile         `json:"embedding,omitzero"`
	// Models are the published facts of models. With EndpointModels the endpoint
	// alone decides which models exist.
	Models []catalog.Model `json:"models"`
}

func (p Profile) Model(id string) (catalog.Model, bool) {
	index := slices.IndexFunc(p.Models, func(model catalog.Model) bool { return model.ID == id })
	if index < 0 {
		return catalog.Model{}, false
	}
	return p.Models[index], true
}

// Admit refuses a connection that the provider cannot be called with. Runtime and
// the provider judge with this one rule.
func (p Profile) Admit(connection Connection) error {
	if err := connection.Validate(); err != nil {
		return err
	}
	if connection.Provider != p.ID {
		return fmt.Errorf("model provider: %q cannot use a connection of %q", p.ID, connection.Provider)
	}
	if err := p.AdmitEndpoint(connection.BaseURL); err != nil {
		return err
	}
	if p.Authentication == KeyRequired && connection.APIKey == "" {
		return ErrKeyRequired
	}
	return nil
}

// AdmitEndpoint judges a base URL. An empty one stands for the provider's own.
func (p Profile) AdmitEndpoint(baseURL string) error {
	switch {
	case baseURL == "" && p.EndpointRequired:
		return ErrEndpointRequired
	case baseURL != "" && !p.EndpointRequired && p.Endpoint == (flamemodel.EndpointPolicy{}):
		return flamemodel.ErrEndpointOverride
	default:
		return p.Endpoint.ValidateOverride(baseURL)
	}
}

func (p Profile) Clone() Profile {
	p.Models = slices.Clone(p.Models)
	for index, model := range p.Models {
		p.Models[index] = model.Clone()
	}
	if p.Embedding != nil {
		p.Embedding = new(*p.Embedding)
	}
	return p
}

func (p Profile) Validate() error {
	if _, err := flamemodel.NewProviderIdentity(p.ID); err != nil {
		return err
	}
	if p.Authentication != KeyRequired && p.Authentication != KeyOptional {
		return errors.New("model provider: invalid authentication policy")
	}
	if err := p.Endpoint.Validate(); err != nil {
		return err
	}
	if p.EndpointRequired && p.Endpoint.FixedURL != "" {
		return errors.New("model provider: a fixed endpoint cannot require an override")
	}
	if p.CatalogOnly && p.ModelSource != BundledModels {
		return errors.New("model provider: closed catalog requires bundled models")
	}
	if err := p.validateDefaultModels(); err != nil {
		return err
	}
	return p.validateCatalog()
}

func (p Profile) validateDefaultModels() error {
	switch p.ModelSource {
	case BundledModels:
		if _, err := flamemodel.NewIdentity(p.DefaultModel); err != nil {
			return err
		}
	case EndpointModels:
		if p.DefaultModel != "" {
			return errors.New("model provider: endpoint-owned models cannot declare a bundled default")
		}
	default:
		return errors.New("model provider: invalid model source")
	}
	if p.Embedding != nil && p.Embedding.DefaultModel != "" {
		if _, err := flamemodel.NewIdentity(p.Embedding.DefaultModel); err != nil {
			return err
		}
	}
	return nil
}

func (p Profile) validateCatalog() error {
	seen := make(map[string]struct{}, len(p.Models))
	for _, model := range p.Models {
		if err := model.Validate(); err != nil {
			return err
		}
		if _, err := flamemodel.NewIdentity(model.ID); err != nil {
			return err
		}
		if _, exists := seen[model.ID]; exists {
			return errors.New("model provider: repeated catalog identity")
		}
		seen[model.ID] = struct{}{}
	}
	if _, ok := seen[p.DefaultModel]; p.CatalogOnly && !ok {
		return errors.New("model provider: default model is absent from the closed catalog")
	}
	return nil
}

// ChatModel returns the exact facts published by this provider. Compatible
// endpoints may admit a private model without public metadata.
func (p Profile) ChatModel(id string) (*catalog.Model, error) {
	if entry, found := p.Model(id); found {
		model := entry.Clone()
		return &model, nil
	}
	if p.CatalogOnly {
		return nil, fmt.Errorf("%w: %q for %q", ErrUnlistedModel, id, p.ID)
	}
	return nil, nil
}

var ErrUnlistedModel = fmt.Errorf("%w: model is not in the provider catalog", flamemodel.ErrUnsupported)

type Connection struct {
	Provider string `json:"provider"`
	APIKey   string `json:"apiKey,omitempty"`
	BaseURL  string `json:"baseUrl,omitempty"`
}

func (c Connection) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprintf(state, "Connection{Provider:%q, CredentialPresent:%t, EndpointPresent:%t}", c.Provider, c.APIKey != "", c.BaseURL != "")
}

func (c Connection) Validate() error {
	if _, err := flamemodel.NewProviderIdentity(c.Provider); err != nil {
		return err
	}
	if strings.ContainsFunc(c.APIKey, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return errors.New("model provider: credential contains invalid characters")
	}
	if c.BaseURL == "" {
		return nil
	}
	if endpoint, err := httpguard.ParseEndpoint(c.BaseURL); err != nil || endpoint.HasFragment() {
		return errors.New("model provider: endpoint must be an absolute HTTP(S) URL without userinfo or fragment")
	}
	return nil
}

// ChatRequest names its model in the options of the request.
type ChatRequest struct {
	Connection Connection   `json:"connection"`
	Request    chat.Request `json:"request"`
}

func (r ChatRequest) Validate() error {
	_, err := flamemodel.NewIdentity(r.Request.Options.Model)
	return errors.Join(r.Connection.Validate(), err, r.Request.Validate())
}

// EmbeddingRequest names its model in the options of the request.
type EmbeddingRequest struct {
	Connection Connection        `json:"connection"`
	Request    embedding.Request `json:"request"`
}

func (r EmbeddingRequest) Validate() error {
	_, err := flamemodel.NewIdentity(r.Request.Options.Model)
	return errors.Join(r.Connection.Validate(), err, r.Request.Validate())
}

// VerificationError describes an unsuccessful connection check. Unlike a
// generation failure, it carries no execution or retry evidence.
type VerificationError string

const (
	VerificationUnsupported VerificationError = "verification_unsupported"
	CredentialRejected      VerificationError = VerificationError(InvalidCredentials)
	NotEntitled             VerificationError = "not_entitled"
	QuotaExhausted          VerificationError = "quota_exhausted"
)

func (e VerificationError) Error() string { return string(e) }

type FailureKind string

const (
	Internal            FailureKind = "internal"
	Canceled            FailureKind = "canceled"
	Timeout             FailureKind = "timeout"
	InvalidCredentials  FailureKind = "invalid_credentials"
	InsufficientBalance FailureKind = "insufficient_balance"
	RateLimited         FailureKind = "rate_limited"
	ProviderRejected    FailureKind = "provider_rejected"
	ProviderUnavailable FailureKind = "provider_unavailable"
)

func (FailureKind) JSONSchemaEnum() []string {
	return []string{string(Internal), string(Canceled), string(Timeout), string(InvalidCredentials), string(InsufficientBalance), string(RateLimited), string(ProviderRejected), string(ProviderUnavailable)}
}

type Failure struct {
	Kind             FailureKind                `json:"kind"`
	Execution        coreinvocation.FailureKind `json:"execution"`
	RetryAfterMillis int64                      `json:"retryAfterMillis,omitzero" jsonschema:"minimum=0"`
}

func (f Failure) Validate() error {
	if !slices.Contains(f.Kind.JSONSchemaEnum(), string(f.Kind)) || !f.Execution.Valid() || f.RetryAfterMillis < 0 {
		return errors.New("model provider: invalid failure evidence")
	}
	return nil
}

type EmbeddingResult struct {
	Response *embedding.Response `json:"response,omitzero"`
	// Space names the vector space of a response. Only vectors of one space can be
	// compared.
	Space   string   `json:"space,omitzero"`
	Failure *Failure `json:"failure,omitzero"`
}

type TokenCount struct {
	Count   *int64   `json:"count,omitzero" jsonschema:"minimum=0"`
	Failure *Failure `json:"failure,omitzero"`
}

func (r EmbeddingResult) Validate() error {
	if r.Failure != nil {
		if r.Response != nil || r.Space != "" {
			return errors.New("model provider: conflicting embedding outcomes")
		}
		return r.Failure.Validate()
	}
	if r.Response == nil {
		return errors.New("model provider: missing embedding outcome")
	}
	if strings.TrimSpace(r.Space) == "" {
		return errors.New("model provider: vector space is required")
	}
	return r.Response.Validate()
}

func (c TokenCount) Validate() error {
	if c.Failure != nil {
		if c.Count != nil {
			return errors.New("model provider: conflicting token count outcomes")
		}
		return c.Failure.Validate()
	}
	if c.Count == nil || *c.Count < 0 {
		return errors.New("model provider: missing or negative token count")
	}
	return nil
}

var profilesMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ProfilesRequest, []Profile], frame.MethodConfig{Name: "flame.model-provider/profiles.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read policies and published model facts for the requested providers hosted by this adapter."})

func ProfilesMethod() (frame.TypedMethod[ProfilesRequest, []Profile], error) { return profilesMethod() }

var remoteModelsMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Connection, []string], frame.MethodConfig{Name: "flame.model-provider/remote-models.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read model identities from the exact configured provider endpoint."})

func RemoteModelsMethod() (frame.TypedMethod[Connection, []string], error) {
	return remoteModelsMethod()
}

var verifyMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Connection, struct{}], frame.MethodConfig{Name: "flame.model-provider/verify.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Prove the exact configured connection authenticates with its provider."})

func VerifyMethod() (frame.TypedMethod[Connection, struct{}], error) { return verifyMethod() }

var streamMethod = plugincontract.DeclareMethod(frame.NewTypedStreamingMethod[ChatRequest, chat.ResponseDelta, StreamReceipt], frame.MethodConfig{Name: "flame.model-provider/stream.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Answer one chat request with the provider's own deltas, and bind their complete response to the final receipt."})

func StreamMethod() (frame.TypedStreamingMethod[ChatRequest, chat.ResponseDelta, StreamReceipt], error) {
	return streamMethod()
}

var countMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ChatRequest, TokenCount], frame.MethodConfig{Name: "flame.model-provider/count.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Count the input tokens of one complete chat request, only for a provider whose profile offers token counting."})

func CountMethod() (frame.TypedMethod[ChatRequest, TokenCount], error) { return countMethod() }

var embedMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[EmbeddingRequest, EmbeddingResult], frame.MethodConfig{Name: "flame.model-provider/embed.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Execute one embedding exchange and preserve the complete provider response with its vector space."})

func EmbedMethod() (frame.TypedMethod[EmbeddingRequest, EmbeddingResult], error) {
	return embedMethod()
}

var published = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation},
	profilesMethod, remoteModelsMethod, verifyMethod, streamMethod, countMethod, embedMethod,
)

func Contract() (*plugincontract.Capability, error) { return published() }
