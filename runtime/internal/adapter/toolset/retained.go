package toolset

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type workflowOffers struct {
	Plan          bool `json:"plan,omitzero"`
	UnplannedExit bool `json:"unplannedExit,omitzero"`
	CreateGoal    bool `json:"createGoal,omitzero"`
	ProposeSkill  bool `json:"proposeSkill,omitzero"`
}

type Capture struct {
	ScriptEngine extension.ContributionSource `json:"scriptEngine,omitzero"`
	Skills       []skillprovider.Choice       `json:"skills,omitempty"`
	InstalledMCP []domaintool.Ref             `json:"installedMcp,omitempty"`
	UserMCP      []mcp.UserToolBinding        `json:"userMcp,omitempty"`
	Workflows    workflowOffers               `json:"workflows,omitzero"`

	CodingWorkspaceTools bool   `json:"codingWorkspaceTools"`
	ShellBackend         string `json:"shellBackend,omitzero"`
}

func (m Manifest) Capture() (Capture, error) {
	capture := Capture{
		CodingWorkspaceTools: m.codingWorkspaceTools,
		ShellBackend:         m.shellBackend,
		Skills:               slices.Clone(m.skills), ScriptEngine: m.scriptEngine, Workflows: m.workflows,
	}
	for _, tools := range [2][]toolcontract.Tool{m.Visible, m.Deferred} {
		for _, executable := range tools {
			ref, err := Identify(executable)
			if err != nil {
				return Capture{}, err
			}
			source, _, remote := ref.MCP()
			if !remote {
				continue
			}
			if _, installed := source.Origin().Installation(); installed {
				capture.InstalledMCP = append(capture.InstalledMCP, ref)
				continue
			}
			authority, err := SourceFingerprint(executable, ref)
			if err != nil {
				return Capture{}, err
			}
			capture.UserMCP = append(capture.UserMCP, mcp.UserToolBinding{Reference: ref, Authority: authority})
		}
	}
	slices.SortFunc(capture.InstalledMCP, func(a, b domaintool.Ref) int { return cmp.Compare(a.String(), b.String()) })
	slices.SortFunc(capture.UserMCP, func(a, b mcp.UserToolBinding) int {
		return cmp.Compare(a.Reference.String(), b.Reference.String())
	})
	return capture, nil
}

func (c Capture) Validate() error {
	if c.ShellBackend != "" {
		if !c.CodingWorkspaceTools {
			return errors.New("toolset: a captured shell requires coding workspace tools")
		}
		if _, err := framevalue.ParseDigest(c.ShellBackend); err != nil {
			return fmt.Errorf("toolset: captured Shell backend: %w", err)
		}
	}
	if c.ScriptEngine != (extension.ContributionSource{}) {
		if err := c.ScriptEngine.Validate(); err != nil {
			return fmt.Errorf("toolset: captured script engine: %w", err)
		}
	}
	for index, choice := range c.Skills {
		if choice.Name == "" || slices.ContainsFunc(c.Skills[:index], func(earlier skillprovider.Choice) bool { return earlier.Name == choice.Name }) {
			return errors.New("toolset: captured Skills require distinct names")
		}
	}
	for index, ref := range c.InstalledMCP {
		source, _, remote := ref.MCP()
		if _, installed := source.Origin().Installation(); !remote || !installed || slices.Contains(c.InstalledMCP[:index], ref) {
			return fmt.Errorf("%w: capture requires distinct installed MCP tool references", plugin.ErrInvalid)
		}
	}
	for index, binding := range c.UserMCP {
		if err := binding.Validate(); err != nil {
			return fmt.Errorf("toolset: captured user MCP Tool: %w", err)
		}
		if slices.ContainsFunc(c.UserMCP[:index], func(existing mcp.UserToolBinding) bool {
			return binding.Reference == existing.Reference
		}) {
			return fmt.Errorf("%w: capture requires distinct user MCP tool references", plugin.ErrInvalid)
		}
	}
	return nil
}

type Retained struct {
	Capture
	Bindings  []plugin.Activation
	Resources []plugin.Dependency
	UserTools map[domaintool.Ref]toolcontract.Tool
}

func (r *Retained) validate() error {
	if r == nil {
		return nil
	}
	for _, binding := range r.Bindings {
		if err := binding.Validate(); err != nil {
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
