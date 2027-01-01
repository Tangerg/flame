// Package codemode binds a script engine to the read-only Tools captured for one Run call.
package codemode

import (
	"encoding/json/jsontext"
	"time"

	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const Reference = "flame.code-mode.v2"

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

// Each observation occupies its original call index. Once the host replies,
// it owns the request and the engine reports only delivery to JavaScript.
type Observation struct {
	Pending  Call `json:"pending,omitzero"`
	Received bool `json:"received,omitempty"`
}

type Outcome struct {
	Status builtin.ScriptStatus `json:"status"`
	Error  string               `json:"error,omitempty"`
	Output string               `json:"output,omitempty"`
	Calls  []Observation        `json:"calls"`
}

var runMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Request, Outcome], frame.MethodConfig{
	Name: "flame.code-mode/run.v2", Kind: frame.Query, Target: string(extension.ComponentScopeSession),
	Description: "Run JavaScript with the tools captured for the original Run call.",
})

func RunMethod() (frame.TypedMethod[Request, Outcome], error) { return runMethod() }

var published = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{
	Reference: Reference, Composition: plugincontract.Selection, Scope: string(extension.ComponentScopeSession),
}, runMethod)

func Contract() (*plugincontract.Capability, error) { return published() }

var toolMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ToolRequest, Settlement], frame.MethodConfig{
	Name: "flame.code-mode/call-tool.v1", Kind: frame.Query, Target: string(extension.ComponentScopeSession),
	Description: "Call a read-only Tool declared by the approved script.",
})

func ToolMethod() (frame.TypedMethod[ToolRequest, Settlement], error) { return toolMethod() }
