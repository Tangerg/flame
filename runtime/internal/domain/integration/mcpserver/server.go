package mcpserver

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/duration"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type Transport string

const (
	TransportStdio          Transport = "stdio"
	TransportStreamableHTTP Transport = "http"
)

type Server struct {
	// Connector is the installation whose directory lists the server. A draft has
	// none.
	Connector identity.InstallationID
	Name      Name

	DirectoryRevision string

	Enabled bool

	Description string

	Connection Connection

	// HandshakeMS is how long the server may take to connect and to list its
	// Tools.
	HandshakeMS duration.PositiveMilliseconds
}

func (s Server) Clone() Server {
	if s.Connection != nil {
		s.Connection = s.Connection.clone()
	}
	return s
}

func (s Server) Transport() Transport {
	if s.Connection == nil {
		return ""
	}
	return s.Connection.Transport()
}

// Credential-bearing fields stay redacted for every fmt verb so %+v or %#v in
// diagnostics cannot leak them.
func (s Server) Format(state fmt.State, _ rune) {
	var connection string
	switch c := s.Connection.(type) {
	case StdioConnection:
		connection = fmt.Sprintf("Command:%q, Args:%d, Env:%s, Dir:%q", c.Command, len(c.Args), secret.Presence(len(c.Env) > 0), c.Dir)
	case HTTPConnection:
		connection = fmt.Sprintf("URL:%s, Authorization:%s, Headers:%s", secret.Presence(c.URL != ""), secret.Presence(c.Authorization.Present()), secret.Presence(len(c.Headers) > 0))
	}
	_, _ = fmt.Fprintf(state, "Server{Name:%q, Transport:%q, Enabled:%t, Description:%q, %s, HandshakeMS:%d}",
		s.Name, s.Transport(), s.Enabled, s.Description, connection, s.HandshakeMS)
}

func (s Server) Validate() error {
	if err := s.Name.Validate(); err != nil {
		return err
	}
	if !s.HandshakeMS.Valid() {
		return fmt.Errorf("mcpserver %q: the connection time is not between 1 and %d milliseconds", s.Name, duration.MaxMilliseconds)
	}
	if err := ValidateConnection(s.Connection); err != nil {
		return fmt.Errorf("mcpserver %q: %w", s.Name, err)
	}
	return nil
}

func ValidateConnection(connection Connection) error {
	switch connection.(type) {
	case nil:
		return errors.New("a connection is required")
	case StdioConnection, HTTPConnection:
		return connection.validate()
	default:
		return errors.New("connection must be a value variant")
	}
}
