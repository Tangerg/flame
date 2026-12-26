package mcpserver

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/httpguard"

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

// OAuthSession is what an authorization leaves behind: the client that a person
// authorized, and the token that this client renews.
type OAuthSession struct {
	Client OAuthClient `json:"client"`
	Token  OAuthToken  `json:"token"`
}

type OAuthClient struct {
	ID               string              `json:"id"`
	Secret           string              `json:"secret,omitempty"`
	Authentication   OAuthAuthentication `json:"authentication"`
	AuthorizationURL string              `json:"authorizationUrl"`
	TokenURL         string              `json:"tokenUrl"`
	RedirectURL      string              `json:"redirectUrl"`
	Scopes           []string            `json:"scopes,omitempty"`
}

type OAuthToken struct {
	Access  string    `json:"access"`
	Type    string    `json:"type,omitempty"`
	Refresh string    `json:"refresh,omitempty"`
	Expiry  time.Time `json:"expiry,omitzero"`
}

// OAuthAuthentication is how a client proves its identity to the token issuer.
type OAuthAuthentication string

const (
	// OAuthAuthenticationDetected leaves it to the client to find out.
	OAuthAuthenticationDetected   OAuthAuthentication = "detected"
	OAuthAuthenticationParameters OAuthAuthentication = "parameters"
	OAuthAuthenticationHeader     OAuthAuthentication = "header"
)

func (s OAuthSession) Validate() error {
	if s.Client.ID == "" {
		return errors.New("mcpserver: oauth client id is empty")
	}
	switch s.Client.Authentication {
	case OAuthAuthenticationDetected, OAuthAuthenticationParameters, OAuthAuthenticationHeader:
	default:
		return fmt.Errorf("mcpserver: unknown oauth client authentication %q", s.Client.Authentication)
	}
	for _, endpoint := range []struct{ field, url string }{
		{"authorization", s.Client.AuthorizationURL}, {"token", s.Client.TokenURL}, {"redirect", s.Client.RedirectURL},
	} {
		if _, err := httpguard.ParseEndpoint(endpoint.url); err != nil {
			return fmt.Errorf("mcpserver: oauth %s URL is not an absolute HTTP(S) URL", endpoint.field)
		}
	}
	if s.Token.Access == "" {
		return errors.New("mcpserver: oauth access token is empty")
	}
	return nil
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
