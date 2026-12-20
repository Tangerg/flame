package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func presentToolID(ref tool.Ref, authority framevalue.Digest) protocol.ToolID {
	id := protocol.ToolID{Version: ref.Version(), Fingerprint: ref.Fingerprint(authority).String()}
	if name, ok := ref.BuiltIn(); ok {
		id.Name, id.Origin = string(name), protocol.ToolBuiltin
	} else {
		server, remote, _ := ref.MCP()
		id.Name, id.Origin = remote.String(), protocol.ToolMCP
		id.ServerID = server.Key()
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
