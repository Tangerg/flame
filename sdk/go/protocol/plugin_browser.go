package protocol

//go:generate go run ./internal/browsergen

type OpenPluginBrowserRealmRequest struct {
	OperationID string                `json:"operationId"`
	ResumeToken string                `json:"resumeToken"`
	Resume      *PluginBrowserRealmID `json:"resume,omitzero"`
}

type PluginBrowserSession struct {
	PreparationCapacity      int                      `json:"preparationCapacity"`
	Authority                PluginBrowserAuthority   `json:"authority"`
	Realm                    PluginBrowserRealmID     `json:"realm"`
	Credential               string                   `json:"credential"`
	ControlEndpoint          string                   `json:"controlEndpoint"`
	MaximumMessageBytes      int                      `json:"maximumMessageBytes"`
	ProofCapacity            int                      `json:"proofCapacity"`
	PollIntervalMilliseconds int                      `json:"pollIntervalMilliseconds"`
	ComponentContract        PluginBrowserContractRef `json:"componentContract"`
}

type AcquirePluginComponentRequest struct {
	PluginReleaseRef
	OperationID string               `json:"operationId"`
	ParentUseID string               `json:"parentUseId,omitzero"`
	Realm       PluginBrowserRealmID `json:"realm"`
	ComponentID string               `json:"componentId"`
}

type ClosePluginBrowserRealmRequest struct {
	Credential string `json:"credential"`
}

type PluginBrowserRetention struct {
	Realm       PluginBrowserRealmID `json:"realm"`
	ExecutionID string               `json:"executionId"`
	UseID       string               `json:"useId,omitempty"`
	Releases    []PluginReleaseRef   `json:"releases"`
}
