package mcpserver

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
)

var errInvalidName = errors.New("mcpserver: invalid server name")

// Name identifies a server. The connector that lists it is no part of the name,
// so a new release of the connector keeps the server's sessions, approvals and
// waiting Runs.
type Name struct {
	text string
}

func ParseName(raw string) (Name, error) {
	if !identity.ValidMCPServerName(raw) {
		return Name{}, fmt.Errorf(
			"%w: must match %s and contain at most %d characters",
			errInvalidName,
			identity.MCPServerNamePattern(),
			identity.MaximumMCPServerNameCharacters,
		)
	}
	return Name{text: raw}, nil
}

func (n Name) String() string { return n.text }

func (n Name) Compare(other Name) int { return cmp.Compare(n.text, other.text) }

func (n Name) MarshalText() ([]byte, error) { return []byte(n.text), nil }

func (n *Name) UnmarshalText(text []byte) error {
	parsed, err := ParseName(string(text))
	if err != nil {
		return err
	}
	*n = parsed
	return nil
}

func (n Name) Validate() error {
	if n.text == "" {
		return errInvalidName
	}
	return nil
}
