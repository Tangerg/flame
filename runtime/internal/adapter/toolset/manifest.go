package toolset

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
	oteltool "github.com/Tangerg/scope/otel/tool"
)

// An Offer keeps a Tool's source when the model sees a different name or
// middleware wraps the executable.
type Offer struct {
	toolcontract.Tool
	Identity   tool.Identity
	definition toolcontract.Definition
}

func (o *Offer) Definition() toolcontract.Definition { return o.definition }
func (o *Offer) Unwrap() toolcontract.Tool           { return o.Tool }

// A Manifest and its recovery capture belong to one Run. Both are read-only
// after resolution, even when the provider publishes new tools.
type Manifest struct {
	Plugins   []plugin.Dependency
	Visible   []*Offer
	Deferred  []*Offer
	Capture   Capture
	discovery *Discovery
	close     func() error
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
			if result == nil || result.Name != string(builtin.SearchTools) || result.IsError {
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
	Manifest
	skillDirectory string
	script         ScriptTool
	disabled       []*Offer
	err            error
}

func (m *manifestBuilder) direct(tools ...toolcontract.Tool) {
	m.Visible = m.appendBuiltIns(m.Visible, tools)
}

func (m *manifestBuilder) deferTools(tools ...toolcontract.Tool) {
	m.Deferred = m.appendBuiltIns(m.Deferred, tools)
}

func (m *manifestBuilder) appendBuiltIns(dst []*Offer, tools []toolcontract.Tool) []*Offer {
	for _, executable := range tools {
		if executable == nil {
			continue
		}
		definition := executable.Definition()
		name := builtin.Name(definition.Name)
		ref, err := tool.BuiltIn(name)
		if err != nil {
			m.err = err
			return dst
		}
		definition.Title = name.Title()
		dst = append(dst, &Offer{Tool: executable, Identity: tool.Identity{Ref: ref}, definition: definition})
	}
	return dst
}

func (m *manifestBuilder) finish(telemetry oteltool.Middleware) Manifest {
	releases := m.Capture.Skills.Packages()
	if m.script.Tool != nil {
		m.Capture.ScriptEngine = m.script.Engine.Member()
		releases = append(releases, m.script.Engine.Dependency())
	}
	for _, tools := range [2][]*Offer{m.Visible, m.Deferred} {
		for _, offered := range tools {
			if offered.Identity.Ref.Source().Kind() != tool.BuiltInKind {
				m.Capture.Tools = append(m.Capture.Tools, offered.Identity)
			}
			if release, installed := plugin.ToolRelease(offered.Identity); installed {
				releases = append(releases, release)
			}
			offered.Tool = toolcontract.Wrap(offered.Tool, telemetry.Call)
		}
	}
	slices.SortFunc(m.Capture.Tools, byReference)
	m.Plugins = plugin.CompactDependencies(releases)
	return m.Manifest
}

func (m *manifestBuilder) bindModelNames() error {
	if m.err != nil {
		return m.err
	}
	tools := slices.Concat(m.Visible, m.Deferred)
	refs := make([]tool.Ref, len(tools))
	for index, offered := range tools {
		refs[index] = offered.Identity.Ref
	}
	names := tool.Names(refs)
	assigned := make(map[string]tool.Ref, len(tools))
	for _, offered := range tools {
		ref := offered.Identity.Ref
		name := names[ref]
		if other, found := assigned[name]; found {
			return fmt.Errorf("toolset: duplicate published name %q for %s and %s", name, other, ref)
		}
		assigned[name] = ref
		offered.definition.Name = name
	}
	return nil
}
