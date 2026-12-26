package protocol

// BackendState says how the process of an enabled plugin stands.
//
//flame:enum
type BackendState string

const (
	// BackendIdle starts with its next use.
	BackendIdle     BackendState = "idle"
	BackendStarting BackendState = "starting"
	BackendRunning  BackendState = "running"
	// BackendFailed could not start or ended on its own. Its next use tries again.
	BackendFailed BackendState = "failed"
)

type BackendStatus struct {
	InstallationID string       `json:"installationId"`
	State          BackendState `json:"state"`
}

type RestartBackendRequest struct {
	InstallationID string `json:"installationId"`
}
