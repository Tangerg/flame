package toolset

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/skillcatalog"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/extension"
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
	Skills       skillcatalog.Selection       `json:"skills,omitempty"`
	// Tools are those of plugins and MCP servers, in the order of their
	// references.
	Tools     []tool.Identity `json:"tools,omitempty"`
	Workflows workflowOffers  `json:"workflows,omitzero"`

	CodingWorkspaceTools bool   `json:"codingWorkspaceTools"`
	ShellBackend         string `json:"shellBackend,omitzero"`
}

func (m Manifest) Capture() (Capture, error) {
	capture := Capture{
		CodingWorkspaceTools: m.codingWorkspaceTools,
		ShellBackend:         m.shellBackend,
		Skills:               maps.Clone(m.skills), ScriptEngine: m.scriptEngine, Workflows: m.workflows,
	}
	for _, tools := range [2][]toolcontract.Tool{m.Visible, m.Deferred} {
		for _, executable := range tools {
			identity, err := Identify(executable)
			if err != nil {
				return Capture{}, err
			}
			if identity.Ref.Source().Kind() != tool.BuiltInKind {
				capture.Tools = append(capture.Tools, identity)
			}
		}
	}
	slices.SortFunc(capture.Tools, byReference)
	return capture, nil
}

func byReference(a, b tool.Identity) int { return cmp.Compare(a.Ref.String(), b.Ref.String()) }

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
	if err := c.Skills.Validate(); err != nil {
		return fmt.Errorf("toolset: captured Skills: %w", err)
	}
	for index, captured := range c.Tools {
		if err := captured.Validate(); err != nil {
			return fmt.Errorf("toolset: captured Tool: %w", err)
		}
		if captured.Ref.Source().Kind() == tool.BuiltInKind || index > 0 && byReference(c.Tools[index-1], captured) >= 0 {
			return errors.New("toolset: a capture requires distinct Tools of plugins and MCP servers in order")
		}
	}
	return nil
}

// Retained is what a waiting execution was given, under the plugin releases that
// it keeps.
type Retained struct {
	Capture
	Plugins []plugin.Dependency
}

func (r *Retained) validate() error {
	if r == nil {
		return nil
	}
	return plugin.ValidateDependencies(r.Plugins)
}

func (r *Retained) validateManifest(manifest Manifest) error {
	if r == nil {
		return nil
	}
	for _, release := range manifest.Plugins {
		if !slices.Contains(r.Plugins, release) {
			return fmt.Errorf("%w: the execution was not given release %s", plugin.ErrStale, release)
		}
	}
	return nil
}
