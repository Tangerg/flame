package main

import (
	"errors"

	"github.com/Tangerg/flame/plugins/memory/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

func main() { plugincontract.Publish(define) }

func define() (*plugincontract.Capability, error) {
	list, listErr := frame.NewTypedMethod[wire.ListInput, wire.Page](frame.MethodConfig{Name: wire.List, Kind: frame.Query, Target: extension.ScopeInstallation, Description: "List memory items visible in the requested scope."})
	add, addErr := frame.NewTypedMethod[wire.AddInput, wire.AddResult](frame.MethodConfig{Name: wire.Add, Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Add a human-authored memory item in the requested scope."})
	update, updateErr := frame.NewTypedMethod[wire.UpdateInput, wire.Item](frame.MethodConfig{Name: wire.Update, Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Edit the current content or pin state of a memory item."})
	remove, removeErr := frame.NewTypedMethod[wire.ItemInput, wire.Ack](frame.MethodConfig{Name: wire.Delete, Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Delete one memory item through its private owner."})
	review, reviewErr := frame.NewTypedMethod[wire.ReviewInput, wire.Ack](frame.MethodConfig{Name: wire.Review, Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Apply a human review decision to a pending memory item."})
	if err := errors.Join(listErr, addErr, updateErr, removeErr, reviewErr); err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "flame.memory.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation},
		list.Method(), add.Method(), update.Method(), remove.Method(), review.Method())
}
