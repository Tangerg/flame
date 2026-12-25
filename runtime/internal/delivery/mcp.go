package delivery

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	hostExecutables                Name = "host.executables"
	MCPServersList                 Name = "mcp.servers"
	MCPServersCreate               Name = "mcp.create"
	MCPServersUpdate               Name = "mcp.update"
	MCPServersDelete               Name = "mcp.delete"
	mcpServersTest                 Name = "mcp.test"
	mcpToolsExposure               Name = "mcp.exposure"
	MCPToolsSetExposure            Name = "mcp.setExposure"
	MCPToolsList                   Name = "mcp.tools"
	MCPServersReconnect            Name = "mcp.reconnect"
	MCPAuthorizationAttemptsCreate Name = "mcp.authorize"
	mcpAuthorizationAttemptsGet    Name = "mcp.authorization"
)

func registerMCP(r *Registry) {
	meta := func(name Name, goName string, result reflect.Type, kinds ...protocol.ProblemKind) MethodMeta {
		return MethodMeta{Name: name, GoName: goName, Result: result, Errors: kinds, CapabilityRules: requires(protocol.FeatureMCP)}
	}
	r.query(MethodMeta{Name: hostExecutables, GoName: "ListExecutables", CapabilityRules: requires(protocol.FeatureMCP)}, (*Handler).ListExecutables)
	r.query(meta(MCPServersList, "ListMCPServers", nil), (*Handler).ListMCPServers)
	server := reflect.TypeFor[*protocol.MCPServer]()
	r.external(meta(MCPServersCreate, "CreateMCPServer", server, protocol.ErrPluginRefused, protocol.ErrServerExists, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), directoryReplay((*Handler).createMCPServer))
	r.external(meta(MCPServersUpdate, "UpdateMCPServer", server, protocol.ErrPluginRefused, protocol.ErrServerManaged, protocol.ErrNotFound, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), directoryReplay((*Handler).updateMCPServer))
	r.external(meta(MCPServersDelete, "DeleteMCPServer", reflect.TypeFor[*protocol.Removed](), protocol.ErrPluginRefused, protocol.ErrNotFound, protocol.ErrServerManaged, protocol.ErrServerBusy), directoryReplay((*Handler).deleteMCPServer))
	registerExternalCommand(r, meta(mcpServersTest, "TestMCPServer", nil, protocol.ErrNotFound, protocol.ErrServerManaged, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), (*Handler).testMCPServer)
	r.command(meta(MCPServersReconnect, "ReconnectMCPServer", server, protocol.ErrNotFound, protocol.ErrServerDisabled, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), atomicReplay((*Handler).commitMCPReconnect))
	r.query(meta(MCPToolsList, "ListMCPTools", nil), (*Handler).ListMCPTools)
	r.query(meta(mcpToolsExposure, "ListMCPExposures", nil), (*Handler).ListMCPExposures)
	r.command(meta(MCPToolsSetExposure, "SetMCPToolExposure", reflect.TypeFor[*protocol.MCPExposure](), protocol.ErrNotFound, protocol.ErrSourceChanged), atomicReplay((*Handler).commitMCPToolExposure))
	r.external(meta(MCPAuthorizationAttemptsCreate, "AuthorizeMCPServer", reflect.TypeFor[*protocol.MCPAuthorization](), protocol.ErrPluginRefused, protocol.ErrNotFound, protocol.ErrAuthInProgress, protocol.ErrAuthUnsupported), (*Handler).replayMCPAuthorization)
	r.query(meta(mcpAuthorizationAttemptsGet, "GetMCPAuthorization", nil, protocol.ErrAuthExpired), (*Handler).GetMCPAuthorization)
}
