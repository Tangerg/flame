package mcpserver

import "errors"

type ConnectionState string

const (
	ConnectionDisabled     ConnectionState = "disabled"
	ConnectionDisconnected ConnectionState = "disconnected"
	ConnectionConnecting   ConnectionState = "connecting"
	ConnectionConnected    ConnectionState = "connected"
	ConnectionFailed       ConnectionState = "failed"
	ConnectionNeedsAuth    ConnectionState = "needsAuth"
)

type ConnectionFailure string

const (
	FailureConfiguration ConnectionFailure = "configuration"
	FailureConnection    ConnectionFailure = "connection"
	FailureToolDiscovery ConnectionFailure = "toolDiscovery"
	FailureAuthorization ConnectionFailure = "authorization"
	FailureTimeout       ConnectionFailure = "timeout"
)

// NotConnectedError names a server that work needs and that is not connected.
type NotConnectedError struct{ Server ServerName }

func (e *NotConnectedError) Error() string {
	return "mcp: " + e.Server.String() + " is not connected"
}

// ConnectionStatus says how the connection of a server stands. Only a failed one
// has a Failure, and only a connected one counts Tools.
type ConnectionStatus struct {
	Server    ID
	State     ConnectionState
	Failure   ConnectionFailure
	ToolCount int
}

var ErrAuthorizationRequired = errors.New("mcpserver: authorization required")
