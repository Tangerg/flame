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
	Protocol            string                   `json:"protocol"`
	ControlEndpoint     string                   `json:"controlEndpoint"`
	MaximumMessageBytes int                      `json:"maximumMessageBytes"`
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
	RealmID PluginBrowserRealmID `json:"realmId"`
	// Command is the one that the browser Runtime of the Realm issued for this
	// acquisition. That Runtime withdraws it when no answer arrives.
	Command     PluginBrowserCommandID `json:"command"`
	ComponentID string                 `json:"componentId"`
	Context     ComponentContext       `json:"context"`
	ParentUseID string                 `json:"parentUseId,omitempty"`
}

// Use holds what the Runtime decided about an acquisition. Its caller already
// knows which component it asked for.
type Use struct {
	Context  ComponentContext         `json:"context"`
	Acquired PluginBrowserAcquiredUse `json:"acquired"`
}

type SealRealmRequest struct {
	RealmID PluginBrowserRealmID `json:"realmId"`
	// DocumentDestroyed says that the browser is taking the document away. What it
	// still ran ends with it, and it will not prove any exit itself.
	DocumentDestroyed bool `json:"documentDestroyed,omitempty"`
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
