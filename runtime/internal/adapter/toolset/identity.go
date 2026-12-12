package toolset

import (
	"context"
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
	descriptor, _ := descriptorFor(t.ref)
	definition.Title = descriptor.title
	return definition
}

func (t builtInTool) ToolRef() tool.Ref         { return t.ref }
func (t builtInTool) Unwrap() toolcontract.Tool { return t.Tool }

func CaptureToolCaller(executable toolcontract.Tool, invocation framecall.Invocation) (plugin.ToolCaller, error) {
	captured, found := toolcontract.As[mcp.Tool](executable)
	if !found {
		return plugin.ToolCaller{}, errors.New("toolset: installed Tool has no captured source")
	}
	release, authority, installed := captured.MCPSource().Release()
	if !installed {
		return plugin.ToolCaller{}, errors.New("toolset: Tool has no installed caller")
	}
	return plugin.NewToolCaller(plugin.ToolCallerSnapshot{
		Invocation: invocation, Tool: captured.ToolRef(), Release: release, Authority: authority,
	})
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

type installationActivation interface {
	InstallationActivation() (plugin.Activation, error)
}

func InstallationActivation(executable toolcontract.Tool) (plugin.Activation, error) {
	root, installed := InstallationDependency(executable)
	if !installed {
		return plugin.Activation{}, nil
	}
	source, found := toolcontract.As[installationActivation](executable)
	if !found {
		return plugin.Activation{}, errors.New("toolset: installation tool has no activation proof")
	}
	activation, err := source.InstallationActivation()
	if err != nil {
		return plugin.Activation{}, err
	}
	if err := activation.Validate(); err != nil {
		return plugin.Activation{}, err
	}
	if !activation.DependsOn(root) {
		return plugin.Activation{}, errors.New("toolset: activation omits its source release")
	}
	return activation, nil
}

type frozenInstallationTool struct {
	toolcontract.Tool
	activation plugin.Activation
}

func (t frozenInstallationTool) InstallationActivation() (plugin.Activation, error) {
	return t.activation, nil
}

func (t frozenInstallationTool) Unwrap() toolcontract.Tool { return t.Tool }

func (t frozenInstallationTool) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	original, found := toolcontract.As[activationCaller](t.Tool)
	if !found {
		return toolcontract.Result{}, errors.New("toolset: installed Tool does not support its retained binding")
	}
	return original.CallActivation(ctx, t.activation, invocation)
}

type activationCaller interface {
	CallActivation(context.Context, plugin.Activation, toolcontract.Invocation) (toolcontract.Result, error)
}
