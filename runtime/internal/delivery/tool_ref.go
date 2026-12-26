package delivery

import (
	"cmp"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var toolOrigins = wireVocabulary[tool.SourceKind, protocol.ToolOrigin]{
	{tool.BuiltInKind, protocol.ToolBuiltin},
	{tool.PluginKind, protocol.ToolPlugin},
	{tool.MCPKind, protocol.ToolMCP},
}

func presentToolID(offered tool.Identity) protocol.ToolID {
	source := offered.Ref.Source()
	id := protocol.ToolID{Origin: toolOrigins.mustWire(source.Kind()), Name: offered.Ref.Name(), Fingerprint: offered.Fingerprint().String()}
	switch source.Kind() {
	case tool.PluginKind:
		id.InstallationID = source.Name()
	case tool.MCPKind:
		id.Server = source.Name()
	}
	return id
}

func identifyTool(in protocol.ToolID) (tool.Identity, error) {
	kind, known := toolOrigins.domain(in.Origin)
	if !known {
		return tool.Identity{}, protocol.ErrSourceChanged
	}
	ref, err := tool.Restore(kind, cmp.Or(in.InstallationID, in.Server), in.Name)
	if err != nil {
		return tool.Identity{}, protocol.ErrSourceChanged
	}
	offered := tool.Identity{Ref: ref}
	if kind != tool.BuiltInKind {
		if offered.Authority, err = framevalue.ParseDigest(in.Fingerprint); err != nil {
			return tool.Identity{}, protocol.ErrSourceChanged
		}
	}
	if presentToolID(offered) != in {
		return tool.Identity{}, protocol.ErrSourceChanged
	}
	return offered, nil
}
