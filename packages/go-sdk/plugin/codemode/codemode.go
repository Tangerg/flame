// Package codemode binds a script engine to the read-only Tools captured for one Run call.
package codemode

import (
	"encoding/json/jsontext"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/builtin"
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/frame/sdk/go"
)

const Reference = "flame.code-mode.v1"

const (
	Deadline        = 3 * time.Minute
	MemoryBytes     = 64 << 20
	Calls           = 256
	ConcurrentCalls = 8
	OutputBytes     = 256 << 10
	ResultBytes     = 16 << 20
)

type Tool struct {
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	InputSchema  jsontext.Value `json:"inputSchema"`
	OutputSchema jsontext.Value `json:"outputSchema,omitzero"`
	Source       string         `json:"source"`
}

type Request struct {
	Script string `json:"script" jsonschema:"minLength=1,maxLength=65536"`
	Tools  []Tool `json:"tools" jsonschema:"minItems=1"`
}

type Call struct {
	Tool      string `json:"tool"`
	Arguments string `json:"arguments"`
}

type ToolRequest struct {
	Index int `json:"index" jsonschema:"minimum=0"`
	Call
}

type Settlement struct {
	Status       builtin.ScriptCallStatus `json:"status"`
	Value        jsontext.Value           `json:"value,omitzero"`
	Message      string                   `json:"message,omitempty"`
	OmittedBytes int                      `json:"omittedBytes,omitzero"`
}

type Observation struct {
	Call
	Received bool `json:"received,omitempty"`
}

type Outcome struct {
	Status builtin.ScriptStatus `json:"status"`
	Error  string               `json:"error,omitempty"`
	Output string               `json:"output,omitempty"`
	Calls  []Observation        `json:"calls"`
}

func RunMethod() (*mcp.Method[Request, Outcome], error) {
	return mcp.NewMethod[Request, Outcome](frame.MethodConfig{
		Name: "flame.code-mode/run.v1", Kind: frame.Query, Target: string(extension.ComponentScopeSession),
		Description: "Run JavaScript with the tools captured for the original Run call.",
	})
}

func Contract() (*contract.Capability, error) {
	method, err := RunMethod()
	if err != nil {
		return nil, err
	}
	return contract.NewCapability(contract.CapabilityConfig{
		Reference: Reference, Composition: contract.Selection, Scope: string(extension.ComponentScopeSession),
	}, method.Descriptor())
}

func ToolMethod() (*mcp.Method[ToolRequest, Settlement], error) {
	return mcp.NewMethod[ToolRequest, Settlement](frame.MethodConfig{
		Name: "flame.code-mode/call-tool.v1", Kind: frame.Query, Target: string(extension.ComponentScopeSession),
		Description: "Call a read-only Tool declared by the approved script.",
	})
}
