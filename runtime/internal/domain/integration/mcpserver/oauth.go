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
	Source  Source
	Name    ServerName
	URL     string
	Headers map[string]string
}

func (o OAuthTarget) ID() ID { return o.Source.ID(o.Name) }

func (o OAuthTarget) Fingerprint() framevalue.Digest {
	fields := []string{string(o.Source.Origin().Kind()), o.Source.origin.installation.String(), o.Name.String(), o.Source.connector.String(), o.Source.release.String(), o.URL}
	for _, name := range slices.Sorted(maps.Keys(o.Headers)) {
		fields = append(fields, name, o.Headers[name])
	}
	return identity.DigestStrings(fields...)
}

func (s Server) OAuthTarget() (OAuthTarget, bool) {
	connection, ok := s.Connection.(HTTPConnection)
	if !ok || s.Source.Origin().Kind() != OriginUser || connection.Authorization.Present() {
		return OAuthTarget{}, false
	}
	_, headers, err := connection.Credentials(s.Source, s.Name)
	if err != nil {
		return OAuthTarget{}, false
	}
	return OAuthTarget{Source: s.Source, Name: s.Name, URL: connection.URL, Headers: headers}, true
}
