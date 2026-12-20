package workspace

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"slices"
	"strings"
)

type DiagnosticToolDescriptor struct {
	Identity    protocol.ToolID
	Name        string
	Description string
	Schema      jsontext.Value
}

func (d DiagnosticToolDescriptor) Validate() error {
	name := strings.TrimSpace(d.Name)
	if name == "" {
		return errors.New("diagnostic tool name is empty")
	}
	if name != d.Name {
		return errors.New("diagnostic tool name is not canonical")
	}
	return validateObject("diagnostic tool schema", d.Schema)
}

func (d DiagnosticToolDescriptor) Clone() DiagnosticToolDescriptor {
	d.Schema = slices.Clone(d.Schema)
	return d
}

type DiagnosticToolInvocation struct {
	Tool        DiagnosticToolDescriptor
	Arguments   jsontext.Value
	WorkspaceID string
}

func (i DiagnosticToolInvocation) Validate() error {
	if err := i.Tool.Validate(); err != nil {
		return fmt.Errorf("diagnostic tool invocation: %w", err)
	}
	if strings.TrimSpace(i.WorkspaceID) == "" {
		return errors.New("diagnostic tool invocation workspace is empty")
	}
	return validateObject("diagnostic tool arguments", i.Arguments)
}

type DiagnosticToolResult struct{ JSON jsontext.Value }

func (r DiagnosticToolResult) Validate() error {
	if len(r.JSON) == 0 || !r.JSON.IsValid() {
		return errors.New("diagnostic tool result is not valid JSON")
	}
	return nil
}

func (r DiagnosticToolResult) Clone() DiagnosticToolResult {
	return DiagnosticToolResult{JSON: slices.Clone(r.JSON)}
}

func ParseDiagnosticToolArguments(value string) (jsontext.Value, error) {
	arguments := jsontext.Value(strings.TrimSpace(value))
	if len(arguments) == 0 {
		arguments = jsontext.Value(`{}`)
	}
	if err := validateObject("diagnostic tool arguments", arguments); err != nil {
		return nil, err
	}
	return slices.Clone(arguments), nil
}

func validateObject(name string, value jsontext.Value) error {
	if len(value) == 0 || !value.IsValid() {
		return fmt.Errorf("%s is not valid JSON", name)
	}
	var object map[string]jsontext.Value
	if err := json.Unmarshal(value, &object); err != nil || object == nil {
		return fmt.Errorf("%s must be a JSON object", name)
	}
	return nil
}
