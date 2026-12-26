package tool

import (
	"errors"
	"fmt"
	"unicode/utf8"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var (
	// ErrWithdrawn is a Tool that its source no longer offers as it did before.
	ErrWithdrawn = errors.New("tool: withdrawn by its source")

	errInvalidDefinition = errors.New("tool: invalid definition")
)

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
	Identity Identity
	Enabled  bool
}

func SameDefinition(original, current toolcontract.Definition) bool {
	left, leftErr := framevalue.EncodeJSON(original)
	right, rightErr := framevalue.EncodeJSON(current)
	return leftErr == nil && rightErr == nil && left == right
}

func (t Tool) Validate() error {
	if err := t.Identity.Validate(); err != nil {
		return fmt.Errorf("%w: %w", errInvalidDefinition, err)
	}
	return ValidateDefinition(t.Definition)
}

const (
	// MaxPerSource bounds how many Tools one plugin or MCP server offers.
	MaxPerSource = 2_048

	maxDescriptionBytes = 64 << 10
)

func ValidateCount(offered int) error {
	if offered > MaxPerSource {
		return fmt.Errorf("tool: a source offers more than %d Tools", MaxPerSource)
	}
	return nil
}

func ValidateDefinition(definition toolcontract.Definition) error {
	if err := definition.Validate(); err != nil {
		return fmt.Errorf("%w: %w", errInvalidDefinition, err)
	}
	if !utf8.ValidString(definition.Description) {
		return fmt.Errorf("%w: the description of %q is not valid UTF-8", errInvalidDefinition, definition.Name)
	}
	if size := len(definition.Description); size > maxDescriptionBytes {
		return fmt.Errorf("%w: the description of %q uses %d bytes, maximum %d", errInvalidDefinition, definition.Name, size, maxDescriptionBytes)
	}
	return nil
}
