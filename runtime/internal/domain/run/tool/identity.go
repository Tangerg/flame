package tool

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Identity is a Tool together with what its source was when it offered the
// Tool: the release of a plugin or the connection of an MCP server. Permission
// for one source says nothing about what replaces it.
type Identity struct {
	Ref       Ref               `json:"ref"`
	Authority framevalue.Digest `json:"authority,omitzero"`
}

func (i Identity) IsZero() bool { return i == Identity{} }

func (i Identity) Validate() error {
	if err := i.Ref.Validate(); err != nil {
		return err
	}
	if i.Ref.source.kind == BuiltInKind {
		if !i.Authority.IsZero() {
			return errors.New("tool: a built-in Tool has no authority of its own")
		}
		return nil
	}
	if err := i.Authority.Validate(); err != nil {
		return fmt.Errorf("tool: authority of the source: %w", err)
	}
	return nil
}

// builtInPermissions changes when a built-in Tool may do something else than
// what its rules were written for.
const builtInPermissions = "builtin/1"

// Fingerprint says what a permission for the Tool stands for.
func (i Identity) Fingerprint() framevalue.Digest {
	if i.Ref.source.kind == BuiltInKind {
		return identity.DigestStrings(builtInPermissions, i.Ref.String())
	}
	return i.Authority
}
