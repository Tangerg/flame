package tool

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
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

// Result keeps the producer's choice of structured data or content. A JSON
// document can itself look like a string or a list of media blocks. The
// zero value is a returned result with no content.
type Result struct {
	output toolcontract.Output
}

// TakeResult takes ownership of one presentation. The separate model text
// of a structured result belongs to the model conversation.
func TakeResult(output toolcontract.Output) (Result, error) {
	if len(output.Details) != 0 {
		if len(output.Content) != 0 {
			return Result{}, fmt.Errorf("%w: a recorded result cannot have both details and content", errInvalidResult)
		}
		data := jsontext.Value(output.Details)
		if err := data.Format(canonicalJSON); err != nil {
			return Result{}, fmt.Errorf("%w: %w", errInvalidResult, err)
		}
		output.Details = []byte(data)
	} else if err := output.Validate(); err != nil {
		return Result{}, fmt.Errorf("%w: %w", errInvalidResult, err)
	}
	return Result{output: output}, nil
}

func (r Result) Output() toolcontract.Output { return r.output.Clone() }

func (r Result) IsText() bool {
	return len(r.output.Content) > 0 && !slices.ContainsFunc(r.output.Content, func(block content.Block) bool { return block.Kind == content.Media })
}

func (r Result) Equal(other Result) bool { return reflect.DeepEqual(r.output, other.output) }

func (Result) JSONSchemaModel() any { return toolcontract.Output{}.JSONSchemaModel() }

func (r Result) MarshalJSONTo(encoder *jsontext.Encoder) error {
	return r.output.MarshalJSONTo(encoder)
}

func (r *Result) UnmarshalJSONFrom(decoder *jsontext.Decoder) error {
	var output toolcontract.Output
	if err := output.UnmarshalJSONFrom(decoder); err != nil {
		return err
	}
	value, err := TakeResult(output)
	if err != nil {
		return err
	}
	*r = value
	return nil
}

var exactNumbers = framevalue.Numbers()
