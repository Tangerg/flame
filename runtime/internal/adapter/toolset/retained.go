package toolset

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	framevalue "github.com/Tangerg/frame/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type workflowOffers struct {
	Plan       bool `json:"plan,omitzero"`
	CreateGoal bool `json:"createGoal,omitzero"`
}

type Capture struct {
	SkillDiscovery string           `json:"skillDiscovery,omitzero"`
	MCP            []domaintool.Ref `json:"mcp,omitempty"`
	Workflows      workflowOffers   `json:"workflows,omitzero"`
}

func (m Manifest) Capture() (Capture, error) {
	capture := Capture{SkillDiscovery: m.skillDiscovery, Workflows: m.workflows}
	for _, tools := range [2][]toolcontract.Tool{m.Visible, m.Deferred} {
		for _, executable := range tools {
			ref, err := Identify(executable)
			if err != nil {
				return Capture{}, err
			}
			if ref.Kind() == domaintool.MCPKind {
				capture.MCP = append(capture.MCP, ref)
			}
		}
	}
	slices.SortFunc(capture.MCP, func(a, b domaintool.Ref) int { return cmp.Compare(a.String(), b.String()) })
	return capture, nil
}

func (c Capture) Validate() error {
	if c.SkillDiscovery != "" {
		if _, err := framevalue.ParseDigest(c.SkillDiscovery); err != nil {
			return fmt.Errorf("toolset: captured Skill discovery: %w", err)
		}
	}
	for index, ref := range c.MCP {
		if ref.Kind() != domaintool.MCPKind || slices.Contains(c.MCP[:index], ref) {
			return fmt.Errorf("%w: capture requires distinct MCP tool references", plugin.ErrInvalid)
		}
	}
	return nil
}

type Retained struct {
	Capture
	Bindings  []plugin.Activation
	Resources []plugin.Dependency
}

func (r *Retained) validate() error {
	if r == nil {
		return nil
	}
	for _, binding := range r.Bindings {
		if _, err := plugins.DecodeActivation(binding); err != nil {
			return err
		}
	}
	return plugin.ValidateDependencies(r.Resources)
}

func (r *Retained) validateManifest(manifest Manifest) error {
	if r == nil {
		return nil
	}
	for _, resource := range manifest.Resources {
		if !slices.Contains(r.Resources, resource) {
			return fmt.Errorf("%w: captured content source changed", plugin.ErrStale)
		}
	}
	for _, binding := range manifest.Bindings {
		if !slices.ContainsFunc(r.Bindings, binding.Equal) {
			return fmt.Errorf("%w: restored executable has a different setup binding", plugin.ErrStale)
		}
	}
	return nil
}
