package mcpserver

import (
	"errors"
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var ErrOAuthSessionSuperseded = errors.New("mcpserver: oauth session superseded")

type OAuthTarget struct {
	Connector identity.InstallationID
	Name      Name
	URL       string
	Headers   map[string]string
}

func (o OAuthTarget) Fingerprint() framevalue.Digest {
	fields := []string{o.Name.String(), o.Connector.String(), o.URL}
	for _, name := range slices.Sorted(maps.Keys(o.Headers)) {
		fields = append(fields, name, o.Headers[name])
	}
	return identity.DigestStrings(fields...)
}

func (s Server) OAuthTarget() (OAuthTarget, bool) {
	connection, ok := s.Connection.(HTTPConnection)
	if !ok || connection.Authorization.Present() {
		return OAuthTarget{}, false
	}
	_, headers, err := connection.Credentials(s.Connector, s.Name)
	if err != nil {
		return OAuthTarget{}, false
	}
	return OAuthTarget{Connector: s.Connector, Name: s.Name, URL: connection.URL, Headers: headers}, true
}
