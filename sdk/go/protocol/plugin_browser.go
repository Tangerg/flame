package protocol

import (
	"github.com/Tangerg/flame/sdk/go/extension"
)

//go:generate go run ./internal/browsergen

type OpenRealmRequest struct {
	ResumeToken   string               `json:"resumeToken"`
	ResumeRealmID PluginBrowserRealmID `json:"resumeRealmId,omitzero"`
}

type Realm struct {
	ID                  PluginBrowserRealmID     `json:"id"`
	Authority           PluginBrowserAuthority   `json:"authority"`
	Protocol            string                   `json:"protocol"`
	ControlEndpoint     string                   `json:"controlEndpoint"`
	MaximumMessageBytes int                      `json:"maximumMessageBytes"`
	ProofCapacity       int                      `json:"proofCapacity"`
	PreparationCapacity int                      `json:"preparationCapacity"`
	ComponentContract   PluginBrowserContractRef `json:"componentContract"`
}

type RealmOpened struct {
	Realm      Realm  `json:"realm"`
	Credential string `json:"credential"`
}

type ComponentContext struct {
	Scope          extension.ComponentScope `json:"scope"`
	ClientID       string                   `json:"clientId,omitempty"`
	WorkspaceID    string                   `json:"workspaceId,omitempty"`
	SessionID      string                   `json:"sessionId,omitempty"`
	HistoryID      string                   `json:"historyId,omitempty"`
	Path           string                   `json:"path,omitempty"`
	Version        string                   `json:"version,omitempty"`
	ItemID         string                   `json:"itemId,omitempty"`
	InstallationID string                   `json:"installationId,omitempty"`
}

type AcquireComponentRequest struct {
	ReleaseID
	RealmID     PluginBrowserRealmID `json:"realmId"`
	ComponentID string               `json:"componentId"`
	Context     ComponentContext     `json:"context"`
	ParentUseID string               `json:"parentUseId,omitempty"`
}

type Use struct {
	ReleaseID
	RealmID     PluginBrowserRealmID  `json:"realmId"`
	ComponentID string                `json:"componentId"`
	Context     ComponentContext      `json:"context"`
	Grant       PluginBrowserUseGrant `json:"grant"`
}

type SealRealmRequest struct {
	RealmID PluginBrowserRealmID `json:"realmId"`
}

type RealmClosure struct {
	RealmID     PluginBrowserRealmID `json:"realmId"`
	Sealed      bool                 `json:"sealed"`
	Outstanding int                  `json:"outstanding"`
}

type ListRetentionRequest struct {
	PageQuery
	InstallationID string               `json:"installationId,omitempty"`
	RealmID        PluginBrowserRealmID `json:"realmId,omitzero"`
}

//flame:enum
type RetentionStatus string

const (
	RetentionActive      RetentionStatus = "active"
	RetentionClosing     RetentionStatus = "closing"
	RetentionUnconfirmed RetentionStatus = "unconfirmed"
)

type Retention struct {
	RealmID     PluginBrowserRealmID `json:"realmId"`
	ExecutionID string               `json:"executionId"`
	UseID       string               `json:"useId,omitempty"`
	Releases    []ReleaseID          `json:"releases"`
	Status      RetentionStatus      `json:"status"`
}
