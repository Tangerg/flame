package mcpserver

import (
	"strconv"

	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Credentials and lifecycle settings are excluded so a token rotation does not
// grant authority to a different endpoint; variable-length Args come last behind
// their count so two descriptors cannot frame to the same sequence.
func (s Server) AuthorityFingerprint() framevalue.Digest {
	fields := []string{string(s.Transport()), s.Source.connector.String(), s.Source.release.String(), s.Source.authority.String()}
	return identity.DigestStrings(append(fields, s.Connection.authorityFields()...)...)
}

func (s Server) SameConnection(other Server) bool {
	return s.Source == other.Source && s.Name == other.Name && s.Connection != nil && s.Connection.sameAs(other.Connection)
}

func (s Server) Version() string {
	return identity.DigestStrings(s.ID().Key(), s.DirectoryRevision, s.AuthorityFingerprint().String(), strconv.FormatBool(s.Enabled)).String()
}
