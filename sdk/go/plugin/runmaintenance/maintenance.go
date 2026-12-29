// Package runmaintenance defines the work installed plugins do after a Run.
package runmaintenance

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const Reference = "flame.run-maintenance.v2"

// CompletedRun states what a completed root Run did. These facts never change,
// so a repeated command carries the same input. Everything else a plugin needs
// it reads when it does its work.
type CompletedRun struct {
	RunID      string    `json:"runId"`
	SessionID  string    `json:"sessionId"`
	FinishedAt time.Time `json:"finishedAt"`
	ToolCalls  int64     `json:"toolCalls" jsonschema:"minimum=0"`
	Compacted  bool      `json:"compacted"`
}

var completeMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[CompletedRun, struct{}], frame.MethodConfig{
	Name: "flame.run-maintenance/complete.v2", Kind: frame.Command, Target: extension.ScopeInstallation,
	Description: "Do the plugin's own work after a root Run completed. The user can already continue the conversation meanwhile.",
})

func CompleteMethod() (frame.TypedMethod[CompletedRun, struct{}], error) { return completeMethod() }

var published = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{
	Reference: Reference, Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
}, completeMethod)

func Contract() (*plugincontract.Capability, error) { return published() }
