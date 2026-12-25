package toolset

import (
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type toolIdentity interface{ ToolRef() tool.Ref }

func Identify(executable toolcontract.Tool) (tool.Ref, error) {
	identity, found := toolcontract.As[toolIdentity](executable)
	if !found {
		return tool.Ref{}, errors.New("toolset: executable has no source identity")
	}
	ref := identity.ToolRef()
	return ref, ref.Validate()
}

func SourceFingerprint(executable toolcontract.Tool, ref tool.Ref) (framevalue.Digest, error) {
	authority, found := toolcontract.As[mcp.Tool](executable)
	var source framevalue.Digest
	if found {
		source = authority.SourceFingerprint()
	}
	return source, ref.ValidateFingerprint(source)
}

type builtInTool struct {
	toolcontract.Tool
	ref tool.Ref
}

func (t builtInTool) Definition() toolcontract.Definition {
	definition := t.Tool.Definition()
	name, _ := t.ref.BuiltIn()
	definition.Title = name.Title()
	return definition
}

func (t builtInTool) ToolRef() tool.Ref         { return t.ref }
func (t builtInTool) Unwrap() toolcontract.Tool { return t.Tool }

func CaptureToolCaller(executable toolcontract.Tool, invocation framecall.Invocation) (plugin.ToolCaller, error) {
	captured, found := toolcontract.As[mcp.Tool](executable)
	if !found {
		return plugin.ToolCaller{}, errors.New("toolset: installed Tool has no captured source")
	}
	return plugin.NewToolCaller(plugin.ToolCallerSnapshot{Invocation: invocation, Tool: captured.ToolRef()})
}

func InstallationDependency(executable toolcontract.Tool) (plugin.Dependency, bool) {
	captured, found := toolcontract.As[mcp.Tool](executable)
	if !found {
		return plugin.Dependency{}, false
	}
	source := captured.MCPSource()
	release, _, installed := source.Release()
	if !installed {
		return plugin.Dependency{}, false
	}
	installation, _ := source.Origin().Installation()
	return plugin.Dependency{InstallationID: installation, Digest: release}, true
}
