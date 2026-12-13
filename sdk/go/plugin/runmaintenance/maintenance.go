// Package runmaintenance defines the completed-Run event accepted by installed maintainers.
package runmaintenance

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const Reference = "flame.run-maintenance.v1"

type CompletedRun struct {
	RunID     string `json:"runId"`
	SessionID string `json:"sessionId"`
	ToolCalls int64  `json:"toolCalls" jsonschema:"minimum=0"`
	Compacted bool   `json:"compacted"`
}

var completeMethod = contract.DeclareMethod(frame.NewTypedMethod[CompletedRun, struct{}], frame.MethodConfig{
	Name: "flame.run-maintenance/complete.v1", Kind: frame.Command, Target: extension.ScopeInstallation,
	Description: "Process the completed root Run using its original command identity.",
})

func CompleteMethod() (frame.TypedMethod[CompletedRun, struct{}], error) { return completeMethod() }

var published = contract.DeclareCapability(contract.CapabilityConfig{
	Reference: Reference, Composition: contract.Collection, Scope: extension.ScopeInstallation,
}, completeMethod)

func Contract() (*contract.Capability, error) { return published() }
