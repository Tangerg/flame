package plugin

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/identity"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Activation keeps the original Frame graph immutable across checkpoint and
// command copies. Its projections cannot change that retained identity.
type Activation struct{ evidence *activationEvidence }

type activationEvidence struct {
	binding      framehost.BindingSnapshot
	canonical    framevalue.JSON
	dependencies []Dependency
}

func NewActivation(binding framehost.BindingSnapshot) (Activation, error) {
	canonical, err := binding.Canonical()
	if err != nil {
		return Activation{}, err
	}
	releases := binding.Dependencies()
	dependencies := make([]Dependency, 0, len(releases))
	for _, release := range releases {
		installation, err := identity.ParseHostInstallation(release.InstallationID)
		if err != nil {
			return Activation{}, err
		}
		dependencies = append(dependencies, Dependency{InstallationID: installation, Digest: release.Release})
	}
	return Activation{evidence: &activationEvidence{binding: binding.Clone(), canonical: canonical, dependencies: dependencies}}, nil
}

func (a Activation) Valid() bool { return a.evidence != nil }

func (a Activation) Validate() error {
	if !a.Valid() {
		return fmt.Errorf("%w: original activation is required", ErrInvalid)
	}
	return nil
}

func (a Activation) Binding() framehost.BindingSnapshot {
	if !a.Valid() {
		return framehost.BindingSnapshot{}
	}
	return a.evidence.binding.Clone()
}

func (a Activation) Canonical() framevalue.JSON {
	if !a.Valid() {
		return framevalue.JSON{}
	}
	return a.evidence.canonical
}

func (a Activation) Identity() framevalue.Digest { return a.Canonical().Digest() }

func (a Activation) Dependencies() []Dependency {
	if !a.Valid() {
		return nil
	}
	return slices.Clone(a.evidence.dependencies)
}

func (a Activation) DependsOn(dependency Dependency) bool {
	return a.Valid() && slices.Contains(a.evidence.dependencies, dependency)
}

func (a Activation) HasRoot(source frame.UnitRef) bool {
	if !a.Valid() {
		return false
	}
	binding := a.evidence.binding
	return slices.Contains(binding.UnitRoots, source) || slices.ContainsFunc(binding.Roots, func(root frame.ExportRef) bool {
		return root.UnitRef == source
	})
}

func (a Activation) Equal(b Activation) bool {
	return a.Canonical() == b.Canonical()
}

func CompactActivations(activations []Activation) []Activation {
	byDigest := make(map[string]Activation, len(activations))
	for _, activation := range activations {
		byDigest[activation.Identity().String()] = activation
	}
	result := make([]Activation, 0, len(byDigest))
	for _, digest := range slices.Sorted(maps.Keys(byDigest)) {
		result = append(result, byDigest[digest])
	}
	return result
}
