package toolset

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/promptsource"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"

	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
	oteltool "github.com/Tangerg/scope/otel/tool"
)

type Manifest struct {
	Installations  []plugin.Dependency
	Bindings       []plugin.Activation
	Resources      []plugin.Dependency
	Visible        []toolcontract.Tool
	Deferred       []toolcontract.Tool
	skillDiscovery string
	scriptEngine   extension.ContributionSource
	workflows      workflowOffers
	discovery      *Discovery
	close          func() error

	codingWorkspaceTools bool
	shellBackend         string
}

func (m Manifest) Clone() Manifest {
	m.Installations = slices.Clone(m.Installations)
	m.Bindings = slices.Clone(m.Bindings)
	m.Resources = slices.Clone(m.Resources)
	m.Visible = slices.Clone(m.Visible)
	m.Deferred = slices.Clone(m.Deferred)
	return m
}

func (m Manifest) DeferredCatalog() string {
	if m.discovery == nil {
		return ""
	}
	return m.discovery.Catalog()
}

// RebindDisclosures re-projects search_tools results inherited from earlier
// Runs against this Run's deferred tools. Scope treats every disclosure in the
// transcript as current, so a tool removed since then would otherwise make the
// whole session unable to start another Run.
func (m Manifest) RebindDisclosures(messages []chat.Message) error {
	var project func(toolcontract.Output) (*chat.ToolDiscoveryResult, error)
	if m.discovery != nil {
		project = m.discovery.DiscoveryProjection()
	}
	for _, message := range messages {
		for _, part := range message.Parts {
			result := part.ToolResult
			if result == nil || result.Name != string(builtincontract.SearchTools) || result.IsError {
				continue
			}
			result.Discovery = nil
			if project == nil {
				continue
			}
			disclosure, err := project(result.Output)
			if err != nil {
				return fmt.Errorf("toolset: rebind search_tools result %q: %w", result.ID, err)
			}
			result.Discovery = disclosure
		}
	}
	return nil
}

func (m Manifest) Close() error {
	if m.close == nil {
		return nil
	}
	return m.close()
}

type manifestBuilder struct {
	skillDiscovery promptsource.SkillCapture
	skillDirectory string
	script         ScriptTool
	workflows      workflowOffers
	installations  []plugin.Dependency
	visible        []toolcontract.Tool
	deferred       []toolcontract.Tool
	discovery      *Discovery
	close          func() error
	err            error

	codingWorkspaceTools bool
	shellBackend         string
}

func (m *manifestBuilder) direct(tools ...toolcontract.Tool) {
	for _, candidate := range tools {
		if candidate != nil {
			m.visible = append(m.visible, m.builtIn(candidate))
		}
	}
}

func (m *manifestBuilder) deferTools(tools ...toolcontract.Tool) {
	for _, candidate := range tools {
		if candidate != nil {
			m.deferred = append(m.deferred, m.builtIn(candidate))
		}
	}
}

func (m *manifestBuilder) manifest(telemetry oteltool.Middleware) (Manifest, error) {
	if m.err != nil {
		return Manifest{}, m.err
	}
	installations := slices.Clone(m.installations)
	var bindings []plugin.Activation
	if m.script.Activation.Valid() {
		bindings = append(bindings, m.script.Activation)
		installations = append(installations, m.script.Activation.Dependencies()...)
	}
	if m.skillDiscovery.Activation.Valid() {
		bindings = append(bindings, m.skillDiscovery.Activation)
		installations = append(installations, m.skillDiscovery.Activation.Dependencies()...)
	}
	freeze := func(tools []toolcontract.Tool) ([]toolcontract.Tool, error) {
		frozen := make([]toolcontract.Tool, len(tools))
		for index, executable := range tools {
			activation, err := InstallationActivation(executable)
			if err != nil {
				return nil, err
			}
			if activation.Valid() {
				installations = append(installations, activation.Dependencies()...)
				if !slices.ContainsFunc(bindings, activation.Equal) {
					bindings = append(bindings, activation)
				}
				executable = frozenInstallationTool{Tool: executable, activation: activation}
			}
			frozen[index] = toolcontract.Wrap(executable, telemetry.Call)
		}
		return frozen, nil
	}
	visible, err := freeze(m.visible)
	if err != nil {
		return Manifest{}, err
	}
	deferred, err := freeze(m.deferred)
	if err != nil {
		return Manifest{}, err
	}

	return Manifest{
		Installations:  plugin.CompactDependencies(installations),
		Bindings:       bindings,
		Resources:      plugin.CompactDependencies(m.installations),
		Visible:        visible,
		Deferred:       deferred,
		skillDiscovery: m.skillDiscovery.Command,
		scriptEngine:   m.script.Source,
		workflows:      m.workflows,
		discovery:      m.discovery,
		close:          m.close,

		codingWorkspaceTools: m.codingWorkspaceTools,
		shellBackend:         m.shellBackend,
	}, nil
}

func (m *manifestBuilder) builtIn(executable toolcontract.Tool) toolcontract.Tool {
	ref, err := tool.BuiltIn(builtincontract.Name(executable.Definition().Name))
	if err != nil {
		m.err = err
		return executable
	}
	return builtInTool{Tool: executable, ref: ref}
}

type namedRemoteTool struct {
	toolcontract.Tool
	name string
}

func (t namedRemoteTool) Definition() toolcontract.Definition {
	definition := t.Tool.Definition()
	definition.Name = t.name
	return definition
}

func (t namedRemoteTool) Unwrap() toolcontract.Tool { return t.Tool }

func (m *manifestBuilder) bindModelNames() error {
	if m.err != nil {
		return m.err
	}
	var refs []tool.Ref
	for _, set := range [][]toolcontract.Tool{m.visible, m.deferred} {
		for _, executable := range set {
			ref, err := Identify(executable)
			if err != nil {
				return err
			}
			refs = append(refs, ref)
		}
	}
	conflicts := tool.NameConflicts(refs)
	assigned := make(map[string]tool.Ref)
	for _, set := range [][]toolcontract.Tool{m.visible, m.deferred} {
		for index, executable := range set {
			ref, err := Identify(executable)
			if err != nil {
				return err
			}
			name := ref.NameForCatalog(conflicts[ref])
			if other, found := assigned[name]; found {
				return fmt.Errorf("toolset: duplicate published name %q for %s and %s", name, other, ref)
			}
			assigned[name] = ref
			if name != executable.Definition().Name {
				set[index] = namedRemoteTool{Tool: executable, name: name}
			}
		}
	}
	return nil
}
