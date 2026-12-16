package plugins

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framehost "github.com/Tangerg/frame/sdk/go/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func OriginalActivation(activations []plugin.Activation, server mcpserver.ID, release framevalue.Digest) (plugin.Activation, error) {
	installation, installed := server.Origin().Installation()
	if !installed {
		return plugin.Activation{}, plugin.ErrInvalid
	}
	source := framehost.UnitRef{InstallationID: installation.Host(), Release: release, UnitID: BackendUnit(server.Name())}
	var selected plugin.Activation
	for _, activation := range activations {
		if err := activation.Validate(); err != nil {
			return plugin.Activation{}, err
		}
		if !activation.HasRoot(source) {
			continue
		}
		if selected.Valid() && !selected.Equal(activation) {
			return plugin.Activation{}, fmt.Errorf("%w: multiple retained setup bindings for the same entry", plugin.ErrStale)
		}
		selected = activation
	}
	if !selected.Valid() {
		return plugin.Activation{}, fmt.Errorf("%w: original entry binding is missing", plugin.ErrStale)
	}
	return selected, nil
}

func BindActivations(bindings []ContributionBinding, activations []plugin.Activation) ([]ContributionBinding, error) {
	result := slices.Clone(bindings)
	for index, binding := range result {
		activation, err := OriginalActivation(activations, binding.ServerID(), binding.Digest)
		if err != nil {
			return nil, err
		}
		result[index].Activation = activation
	}
	return result, nil
}
