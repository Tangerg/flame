package toolset

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/skillcatalog"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"

	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
	oteltool "github.com/Tangerg/scope/otel/tool"
)

type Manifest struct {
	// Plugins are the releases that the Tools, the script engine and the Skills
	// come from.
	Plugins      []plugin.Dependency
	Visible      []toolcontract.Tool
	Deferred     []toolcontract.Tool
	skills       skillcatalog.Selection
	scriptEngine extension.ContributionSource
	workflows    workflowOffers
	discovery    *Discovery
	close        func() error

	codingWorkspaceTools bool
	shellBackend         string
}

func (m Manifest) Clone() Manifest {
	m.Plugins = slices.Clone(m.Plugins)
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
	for index, message := range messages {
		if message.Role != chat.RoleTool {
			continue
		}
		// The dispatch can share parts with the replay saved on a compaction item.
		var parts []chat.Part
		for j, part := range message.Parts {
			result := part.ToolResult
			if result == nil || result.Name != string(builtincontract.SearchTools) || result.IsError {
				continue
			}
			updated := *result
			updated.Discovery = nil
			if project != nil {
				disclosure, err := project(result.Output)
				if err != nil {
					return fmt.Errorf("toolset: rebind search_tools result %q: %w", result.ID, err)
				}
				updated.Discovery = disclosure
			}
			if parts == nil {
				parts = slices.Clone(message.Parts)
				messages[index].Parts = parts
			}
			parts[j].ToolResult = &updated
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
	skills         skillcatalog.Selection
	skillDirectory string
	script         ScriptTool
	workflows      workflowOffers
	visible        []toolcontract.Tool
	deferred       []toolcontract.Tool
	disabled       []toolcontract.Tool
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
	releases, err := m.skills.Packages()
	if err != nil {
		return Manifest{}, err
	}
	var engine extension.ContributionSource
	if m.script.Tool != nil {
		engine = m.script.Engine.Member()
		releases = append(releases, m.script.Engine.Dependency())
	}
	for _, tools := range [2][]toolcontract.Tool{m.visible, m.deferred} {
		for index, executable := range tools {
			identity, err := Identify(executable)
			if err != nil {
				return Manifest{}, err
			}
			if release, installed := plugin.ToolRelease(identity); installed {
				releases = append(releases, release)
			}
			tools[index] = toolcontract.Wrap(executable, telemetry.Call)
		}
	}
	return Manifest{
		Plugins:      plugin.CompactDependencies(releases),
		Visible:      m.visible,
		Deferred:     m.deferred,
		skills:       m.skills,
		scriptEngine: engine,
		workflows:    m.workflows,
		discovery:    m.discovery,
		close:        m.close,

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

type namedTool struct {
	toolcontract.Tool
	name string
}

func (t namedTool) Definition() toolcontract.Definition {
	definition := t.Tool.Definition()
	definition.Name = t.name
	return definition
}

func (t namedTool) Unwrap() toolcontract.Tool { return t.Tool }

func (m *manifestBuilder) bindModelNames() error {
	if m.err != nil {
		return m.err
	}
	var refs []tool.Ref
	for _, set := range [][]toolcontract.Tool{m.visible, m.deferred} {
		for _, executable := range set {
			identity, err := Identify(executable)
			if err != nil {
				return err
			}
			refs = append(refs, identity.Ref)
		}
	}
	names := tool.Names(refs)
	assigned := make(map[string]tool.Ref)
	for _, set := range [][]toolcontract.Tool{m.visible, m.deferred} {
		for index, executable := range set {
			identity, err := Identify(executable)
			if err != nil {
				return err
			}
			name := names[identity.Ref]
			if other, found := assigned[name]; found {
				return fmt.Errorf("toolset: duplicate published name %q for %s and %s", name, other, identity.Ref)
			}
			assigned[name] = identity.Ref
			if name != executable.Definition().Name {
				set[index] = namedTool{Tool: executable, name: name}
			}
		}
	}
	return nil
}
