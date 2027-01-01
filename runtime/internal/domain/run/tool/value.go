package tool

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/content"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// Resume and cache lookups compare bytes. Order every object, including
// nested raw values, without rounding numbers or changing their spelling.
var canonicalJSON = json.JoinOptions(
	jsontext.ReorderRawObjects(true),
	jsontext.EscapeForHTML(true),
	jsontext.EscapeForJS(true),
)

var (
	ErrInvalidArguments = errors.New("tool: invalid arguments")
	errInvalidResult    = errors.New("tool: invalid result")
)

type Arguments struct {
	raw string
}

const emptyArguments = "{}"

func ParseArguments(raw string) (Arguments, error) {
	if strings.TrimSpace(raw) == "" {
		return Arguments{}, nil
	}
	return TakeArguments([]byte(raw))
}

// TakeArguments may reuse the caller's buffer while ordering the object.
// Callers must own the bytes, including when admission fails.
func TakeArguments(data []byte) (Arguments, error) {
	raw := jsontext.Value(data)
	if err := raw.Format(canonicalJSON); err != nil {
		return Arguments{}, fmt.Errorf("%w: %w", ErrInvalidArguments, err)
	}
	if raw.Kind() != '{' {
		return Arguments{}, fmt.Errorf("%w: expected an object", ErrInvalidArguments)
	}
	if string(raw) == emptyArguments {
		return Arguments{}, nil
	}
	return Arguments{raw: string(raw)}, nil
}

func (a Arguments) Canonical() string {
	if a.raw == "" {
		return emptyArguments
	}
	return a.raw
}

func (a Arguments) Equal(other Arguments) bool { return a.Canonical() == other.Canonical() }

func (a Arguments) Map() map[string]any {
	var value map[string]any
	if err := json.Unmarshal([]byte(a.Canonical()), &value, exactNumbers); err != nil {
		panic(fmt.Sprintf("tool: corrupt Arguments invariant: %v", err))
	}
	return value
}

func (a Arguments) StringField(name string) (string, bool) {
	value, exists := a.Map()[name]
	if !exists {
		return "", false
	}
	text, ok := value.(string)
	return text, ok
}

func (Arguments) JSONSchemaModel() any { return map[string]any{} }

func (a Arguments) MarshalJSON() ([]byte, error) { return []byte(a.Canonical()), nil }

func (a *Arguments) UnmarshalJSON(data []byte) error {
	parsed, err := TakeArguments(bytes.Clone(data))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

type Result struct {
	raw string
}

func NewResult(value any) (Result, error) {
	encoded, err := json.Marshal(value, canonicalJSON)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", errInvalidResult, err)
	}
	// A native string has no member order or number spelling to normalize.
	if _, text := value.(string); text {
		return Result{raw: string(encoded)}, nil
	}
	return ParseResult(encoded)
}

func ParseResult(data []byte) (Result, error) {
	encoded, err := jsontext.AppendFormat(nil, data, canonicalJSON)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", errInvalidResult, err)
	}
	return Result{raw: string(encoded)}, nil
}

func (r Result) Any() any {
	var value any
	if err := json.Unmarshal([]byte(r.Canonical()), &value, exactNumbers); err != nil {
		panic(fmt.Sprintf("tool: corrupt Result invariant: %v", err))
	}
	return value
}

func (r Result) IsText() bool { return r.Canonical()[0] == '"' }

// Content is what a Tool returned together with media. Text and structured output
// have none.
func (r Result) Content() []content.Block {
	var output toolcontract.Output
	if err := json.Unmarshal([]byte(r.Canonical()), &output); err != nil || len(output.Details) != 0 {
		return nil
	}
	if !slices.ContainsFunc(output.Content, func(block content.Block) bool { return block.Kind == content.Media }) {
		return nil
	}
	return output.Content
}

func (r Result) Canonical() string {
	if r.raw == "" {
		return "null"
	}
	return r.raw
}

func (r Result) Equal(other Result) bool { return r.Canonical() == other.Canonical() }

func (r Result) MarshalJSON() ([]byte, error) { return []byte(r.Canonical()), nil }

func (r *Result) UnmarshalJSON(data []byte) error {
	parsed, err := ParseResult(data)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}

var exactNumbers = framevalue.Numbers()
