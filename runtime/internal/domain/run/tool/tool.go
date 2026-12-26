package tool

import (
	"errors"
	"fmt"
	"unicode/utf8"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var errInvalidDefinition = errors.New("tool: invalid definition")

type Group string

const (
	GroupRoot      Group = "root"
	GroupDelegated Group = "delegated"
)

func (g Group) Valid() bool { return g == GroupRoot || g == GroupDelegated }

// Tool is an entry of the catalog: what its source declares, under the name by
// which a model calls it.
type Tool struct {
	toolcontract.Definition
	Reference Ref
	Authority framevalue.Digest
	Enabled   bool
}

func SameDefinition(original, current toolcontract.Definition) bool {
	left, leftErr := framevalue.EncodeJSON(original)
	right, rightErr := framevalue.EncodeJSON(current)
	return leftErr == nil && rightErr == nil && left == right
}

func (t Tool) Validate() error {
	if err := t.Reference.ValidateFingerprint(t.Authority); err != nil {
		return fmt.Errorf("%w: %w", errInvalidDefinition, err)
	}
	if err := t.Definition.Validate(); err != nil {
		return fmt.Errorf("%w: %w", errInvalidDefinition, err)
	}
	if !utf8.ValidString(t.Description) {
		return fmt.Errorf("%w: Tool %q description is not valid UTF-8", errInvalidDefinition, t.Name)
	}
	return nil
}
