package contract

//go:generate sh -c "go run ../../contractgen | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	"errors"

	"github.com/Tangerg/flame/plugins/methods/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const Export = "project-methods"

type Methods struct {
	Board   frame.TypedMethod[wire.ProjectInput, wire.Board]
	Read    frame.TypedMethod[wire.ExecutionInput, wire.Execution]
	Save    frame.TypedMethod[wire.SaveInput, wire.Version]
	Start   frame.TypedMethod[wire.StartInput, wire.Execution]
	Approve frame.TypedMethod[wire.ApproveInput, wire.Execution]
}

func New() (Methods, error) {
	board, e1 := method[wire.ProjectInput, wire.Board](wire.BoardMethod, frame.Query, "Read the current project method and recent executions.")
	read, e2 := method[wire.ExecutionInput, wire.Execution](wire.ReadMethod, frame.Query, "Read the original method execution and captured evidence.")
	save, e3 := method[wire.SaveInput, wire.Version](wire.SaveMethod, frame.Command, "Save an immutable project method version.")
	start, e4 := method[wire.StartInput, wire.Execution](wire.StartMethod, frame.Command, "Admit one execution of a captured method on a managed worktree.")
	approve, e5 := method[wire.ApproveInput, wire.Execution](wire.ApproveMethod, frame.Command, "Approve or reject the original method report and retain the human decision.")
	return Methods{board, read, save, start, approve}, errors.Join(e1, e2, e3, e4, e5)
}

func method[P, R any](name string, kind frame.MethodKind, description string) (frame.TypedMethod[P, R], error) {
	return frame.NewTypedMethod[P, R](frame.MethodConfig{Name: name, Kind: kind, Target: extension.ScopeInstallation, Description: description})
}

func (m Methods) Capability() (*plugincontract.Capability, error) {
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "flame.methods.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation},
		m.Board.Descriptor(), m.Read.Descriptor(), m.Save.Descriptor(), m.Start.Descriptor(), m.Approve.Descriptor())
}
