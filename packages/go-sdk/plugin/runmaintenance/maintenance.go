// Package runmaintenance defines the completed-Run event accepted by installed maintainers.
package runmaintenance

import (
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/frame/sdk/go"
)

const Reference = "flame.run-maintenance.v1"

type CompletedRun struct {
	RunID     string `json:"runId"`
	SessionID string `json:"sessionId"`
	ToolCalls int64  `json:"toolCalls" jsonschema:"minimum=0"`
	Compacted bool   `json:"compacted"`
}

func CompleteMethod() (*mcp.Method[CompletedRun, struct{}], error) {
	return mcp.NewMethod[CompletedRun, struct{}](frame.MethodConfig{
		Name: "flame.run-maintenance/complete.v1", Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Process the completed root Run using its original command identity.",
	})
}

func Contract() (*contract.Capability, error) {
	method, err := CompleteMethod()
	if err != nil {
		return nil, err
	}
	return contract.NewCapability(contract.CapabilityConfig{
		Reference: Reference, Composition: contract.Collection, Scope: extension.ScopeInstallation,
	}, method.Descriptor())
}
