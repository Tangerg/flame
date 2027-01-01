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
type NotConnectedError struct{ Server Name }

func (e *NotConnectedError) Error() string {
	return "mcp: " + e.Server.String() + " is not connected"
}

// RequestError says why a connected server gave no result.
type RequestError struct {
	Server Name
	// Reason continues a sentence about the server that a client can show.
	Reason string
	// Refused tells that the server answered with an error.
	Refused bool
	Cause   error
}

func (e *RequestError) Error() string {
	text := "mcp: " + e.Server.String() + " " + e.Reason
	if e.Cause != nil {
		text += ": " + e.Cause.Error()
	}
	return text
}

func (e *RequestError) Unwrap() error { return e.Cause }

// ConnectionStatus says how the connection of a server stands. Only a failed one
// has a Failure, and only a connected one counts Tools.
type ConnectionStatus struct {
	Server    Name
	State     ConnectionState
	Failure   ConnectionFailure
	ToolCount int
}

var ErrAuthorizationRequired = errors.New("mcpserver: authorization required")
