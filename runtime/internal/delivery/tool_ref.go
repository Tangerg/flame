package delivery

import (
	"fmt"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func toolRefFromWire(ref protocol.ToolRef) (tool.Ref, error) {
	switch ref.Type {
	case protocol.ToolRefBuiltIn:
		if ref.Server != nil {
			return tool.Ref{}, fmt.Errorf("delivery: built-in Tool cannot have an MCP server")
		}
		return tool.BuiltIn(builtincontract.Name(ref.Name))
	case protocol.ToolRefMCP:
		if ref.Server == nil {
			return tool.Ref{}, fmt.Errorf("delivery: MCP tool source requires a server")
		}
		server, err := mcpServerIDFromWire(*ref.Server)
		if err != nil {
			return tool.Ref{}, err
		}
		name, err := mcpserver.ParseRemoteToolName(ref.Name)
		if err != nil {
			return tool.Ref{}, err
		}
		return tool.MCP(server, name)
	default:
		return tool.Ref{}, fmt.Errorf("delivery: invalid tool source %q", ref.Type)
	}
}

func presentToolRef(ref tool.Ref) (protocol.ToolRef, error) {
	if err := ref.Validate(); err != nil {
		return protocol.ToolRef{}, fmt.Errorf("delivery: project tool reference: %w", err)
	}
	return projectCapturedRef(ref), nil
}

func projectCapturedRef(ref tool.Ref) protocol.ToolRef {
	if name, ok := ref.BuiltIn(); ok {
		return protocol.ToolRef{Type: protocol.ToolRefBuiltIn, Name: string(name)}
	}
	server, remote, _ := ref.MCP()
	id := presentMCPServerID(server)
	return protocol.ToolRef{Type: protocol.ToolRefMCP, Name: remote.String(), Server: &id}
}

func recordedSource(ref tool.Ref, authority framevalue.Digest) *protocol.ToolID {
	if ref == (tool.Ref{}) {
		return nil
	}
	return new(presentToolID(ref, authority))
}

func presentToolID(ref tool.Ref, authority framevalue.Digest) protocol.ToolID {
	id := protocol.ToolID{Version: ref.Version(), Fingerprint: ref.Fingerprint(authority).String()}
	if name, ok := ref.BuiltIn(); ok {
		id.Name, id.Origin = string(name), protocol.ToolBuiltin
	} else {
		_, remote, _ := ref.MCP()
		id.Name, id.Origin = remote.String(), protocol.ToolMCP
		id.ServerID = strings.TrimSuffix(strings.TrimPrefix(ref.String(), string(tool.MCPKind)+":"), ":"+id.Name)
	}
	return id
}

func identifyTool(in protocol.ToolID) (tool.Ref, framevalue.Digest, error) {
	var ref tool.Ref
	var authority framevalue.Digest
	var err error
	switch in.Origin {
	case protocol.ToolBuiltin:
		ref, err = tool.BuiltIn(builtincontract.Name(in.Name))
	case protocol.ToolMCP:
		ref, err = tool.ParseRef(string(tool.MCPKind) + ":" + in.ServerID + ":" + in.Name)
		if err == nil {
			authority, err = framevalue.ParseDigest(in.Fingerprint)
		}
	default:
		return ref, authority, protocol.ErrSourceChanged
	}
	if err != nil || presentToolID(ref, authority) != in {
		return tool.Ref{}, framevalue.Digest{}, protocol.ErrSourceChanged
	}
	return ref, authority, nil
}
