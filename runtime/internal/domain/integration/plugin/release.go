package plugin

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Release is one build of a package that Flame can install.
type Release struct {
	digest      framevalue.Digest
	declaration Declaration
	inventory   Inventory
	omissions   Omissions
}

// Inventory is what the build of a package proves about its files.
type Inventory struct {
	// Targets are the hosts that the backend runs on.
	Targets []Target                           `json:"targets"`
	Modules map[ContributionID]ComponentModule `json:"modules"`
	// Files of the modules by their path in the package.
	Files map[string]File `json:"files"`
}

// Target is a host that a package was built for.
type Target struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

// ComponentModule is the program of a component.
type ComponentModule struct {
	// Profile identifies the modules of the host that the program was built for.
	Profile string `json:"profile"`
	// Paths of the program's own modules, the entry first.
	Paths []string `json:"paths"`
	// Shared are the modules that the host supplies.
	Shared []string `json:"shared"`
}

type File struct {
	Bytes  int64             `json:"bytes"`
	Digest framevalue.Digest `json:"digest"`
}

// Omissions are the parts of a package that the package standard has a client
// leave out and report, instead of refusing the package.
type Omissions struct {
	Fields []string       `json:"fields"`
	Skills []OmittedSkill `json:"skills"`
}

type OmittedSkill struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func NewRelease(digest framevalue.Digest, declaration Declaration, inventory Inventory, omissions Omissions) (Release, error) {
	if err := digest.Validate(); err != nil {
		return Release{}, fmt.Errorf("%w: release digest: %w", ErrInvalid, err)
	}
	declaration, err := declaration.Admit()
	if err != nil {
		return Release{}, err
	}
	if err := inventory.validate(declaration); err != nil {
		return Release{}, Refuse(err)
	}
	return Release{digest: digest, declaration: declaration, inventory: inventory.clone(), omissions: omissions.clone()}, nil
}

func (i Inventory) validate(declaration Declaration) error {
	if (declaration.Backend == nil) != (len(i.Targets) == 0) {
		return errors.New("the build has targets exactly for a backend")
	}
	if declaration.Backend != nil && declaration.Backend.Runtime == Native && len(i.Targets) != 1 {
		return errors.New("a native backend is built for one host")
	}
	if len(i.Modules) != len(declaration.Components) {
		return errors.New("the build has a module for each component and no other")
	}
	for _, component := range declaration.Components {
		module := i.Modules[component.ID]
		if module.Profile == "" || len(module.Paths) == 0 || module.Paths[0] != component.Entry {
			return fmt.Errorf("the build has no module for the component %q", component.ID)
		}
		for _, path := range module.Paths {
			if _, found := i.Files[path]; !found {
				return fmt.Errorf("the build has no file %q, which the component %q loads", path, component.ID)
			}
		}
	}
	return nil
}

func (i Inventory) clone() Inventory {
	i.Targets = slices.Clone(i.Targets)
	i.Files = maps.Clone(i.Files)
	i.Modules = maps.Clone(i.Modules)
	for id, module := range i.Modules {
		i.Modules[id] = module.clone()
	}
	return i
}

func (m ComponentModule) clone() ComponentModule {
	m.Paths = slices.Clone(m.Paths)
	m.Shared = slices.Clone(m.Shared)
	return m
}

func (o Omissions) clone() Omissions {
	return Omissions{Fields: slices.Clone(o.Fields), Skills: slices.Clone(o.Skills)}
}

func (r Release) Digest() framevalue.Digest { return r.digest }
func (r Release) Name() string              { return r.declaration.Name }
func (r Release) Version() string           { return r.declaration.Version }
func (r Release) Isolated() bool            { return r.declaration.Isolated }

func (r Release) Label() Label { return r.declaration.Label.clone().Titled(r.declaration.Name) }

func (r Release) Declaration() Declaration { return r.declaration.clone() }
func (r Release) Inventory() Inventory     { return r.inventory.clone() }
func (r Release) Omissions() Omissions     { return r.omissions.clone() }

func (r Release) RunsOn(host Target) bool { return slices.Contains(r.inventory.Targets, host) }

// NativeHost is the one that a native backend was built for.
func (r Release) NativeHost() (Target, bool) {
	if r.declaration.Backend == nil || r.declaration.Backend.Runtime != Native {
		return Target{}, false
	}
	return r.inventory.Targets[0], true
}

func (r Release) Module(component ContributionID) (ComponentModule, bool) {
	module, found := r.inventory.Modules[component]
	return module.clone(), found
}

// Asset is a file that a component loads.
type Asset struct {
	File
	Path string
}

func (r Release) Asset(component ContributionID, path string) (Asset, bool) {
	if !slices.Contains(r.inventory.Modules[component].Paths, path) {
		return Asset{}, false
	}
	return Asset{File: r.inventory.Files[path], Path: path}, true
}

func (r Release) input(id string) (Input, bool) {
	index := slices.IndexFunc(r.declaration.Inputs, func(input Input) bool { return input.ID == id })
	if index < 0 {
		return Input{}, false
	}
	return r.declaration.Inputs[index], true
}

func (r Release) declaresSkill(name string) bool {
	return slices.ContainsFunc(r.declaration.Skills, func(skill Skill) bool { return skill.Name == name })
}
