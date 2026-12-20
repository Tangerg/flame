package protocol

import "time"

type DiscoverResponse struct {
	Revision string `json:"revision"`
	ServerInfo
	ServerCapabilities
	Methods    []string  `json:"methods"`
	ServerTime time.Time `json:"serverTime"`
}

type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// InstanceID is fresh for every Bootstrap instance and must never be used as a
// durable storage or idempotency namespace.
type ServerInfo struct {
	InstanceID       string       `json:"instanceId"`
	Name             string       `json:"name"`
	Version          string       `json:"build"`
	DefaultWorkspace WorkspaceRef `json:"defaultWorkspace"`
	Home             string       `json:"home"`
}
