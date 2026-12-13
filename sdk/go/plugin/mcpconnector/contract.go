package mcpconnector

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"
)

type Methods struct {
	Recover     frame.TypedMethod[mcpconnector.Recovery, mcpconnector.Decision]
	List        frame.TypedMethod[mcpconnector.Selector, mcpconnector.Directory]
	Change      frame.TypedMethod[mcpconnector.Change, mcpconnector.Decision]
	Start       frame.TypedMethod[mcpconnector.Start, mcpconnector.StartDecision]
	RetireStart frame.TypedMethod[mcpconnector.Start, mcpconnector.StartDecision]
	Finish      frame.TypedMethod[mcpconnector.Completion, mcpconnector.Decision]
	Get         frame.TypedMethod[mcpconnector.Request, mcpconnector.AttemptResult]
	Contract    *plugincontract.Capability
}

func method[P, R any](name, description string, kind frame.MethodKind) (frame.TypedMethod[P, R], error) {
	return frame.NewTypedMethod[P, R](frame.MethodConfig{Name: mcpconnector.Namespace + "/" + name + "." + mcpconnector.Version, Description: description, Kind: kind, Target: extension.ScopeInstallation})
}

func NewMethods() (Methods, error) {
	methods, err := compiledMethods()
	if err != nil {
		return Methods{}, err
	}
	methods.Contract = new(*methods.Contract)
	return methods, nil
}

var compiledMethods = sync.OnceValues(func() (Methods, error) {
	var m Methods
	var err error
	if m.Recover, err = method[mcpconnector.Recovery, mcpconnector.Decision]("recover", "Mark interrupted attempts from earlier Runtime connection epochs as unconfirmed.", frame.Command); err != nil {
		return m, err
	}
	if m.List, err = method[mcpconnector.Selector, mcpconnector.Directory]("list", "List external servers and their opaque host launch grants.", frame.Query); err != nil {
		return m, err
	}
	if m.Change, err = method[mcpconnector.Change, mcpconnector.Decision]("change", "Compare and change one external directory entry.", frame.Command); err != nil {
		return m, err
	}
	if m.Start, err = method[mcpconnector.Start, mcpconnector.StartDecision]("authorize", "Begin an authorization attempt against the current enabled entry.", frame.Command); err != nil {
		return m, err
	}
	if m.RetireStart, err = method[mcpconnector.Start, mcpconnector.StartDecision]("retire-authorization-start", "Return the original authorization start decision or retire the command before it can accept an attempt.", frame.Command); err != nil {
		return m, err
	}
	if m.Finish, err = method[mcpconnector.Completion, mcpconnector.Decision]("settle", "Record the original authorization attempt's terminal result.", frame.Command); err != nil {
		return m, err
	}
	if m.Get, err = method[mcpconnector.Request, mcpconnector.AttemptResult]("attempt", "Read a retained external authorization attempt.", frame.Query); err != nil {
		return m, err
	}
	m.Contract, err = plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: mcpconnector.Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, m.Recover.Method(), m.List.Method(), m.Change.Method(), m.Start.Method(), m.RetireStart.Method(), m.Finish.Method(), m.Get.Method())
	return m, err
})
