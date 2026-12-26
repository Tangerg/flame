package conversation

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// ToolArgumentOverride is the JSON object that a Tool gets instead of the
// arguments that the model wrote.
type ToolArgumentOverride struct{ document framevalue.JSON }

// Duplicate keys are rejected because last-value-wins decoding would make the
// reviewed text and the executed arguments disagree.
func ParseToolArgumentOverride(encoded []byte) (*ToolArgumentOverride, error) {
	document, err := framevalue.ParseJSON(encoded)
	if err != nil {
		return nil, fmt.Errorf("tool argument override: %w", err)
	}
	if document.Bytes().Kind() != '{' {
		return nil, errors.New("tool argument override must be a JSON object")
	}
	return &ToolArgumentOverride{document: document}, nil
}

func (t *ToolArgumentOverride) Validate() error {
	if t == nil || t.document == (framevalue.JSON{}) {
		return errors.New("tool argument override is not constructed")
	}
	return nil
}

func (t *ToolArgumentOverride) JSON() jsontext.Value {
	if t == nil {
		return nil
	}
	return t.document.Bytes()
}

func (t ToolArgumentOverride) MarshalJSON() ([]byte, error) { return t.document.MarshalJSON() }

func (t *ToolArgumentOverride) UnmarshalJSON(encoded []byte) error {
	parsed, err := ParseToolArgumentOverride(encoded)
	if err != nil {
		return err
	}
	*t = *parsed
	return nil
}

func (ToolArgumentOverride) JSONSchemaModel() any { return map[string]any{} }
