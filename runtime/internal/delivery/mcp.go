package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	hostExecutables                Name = "host.executables"
	MCPServersList                 Name = "mcp.servers"
	MCPServersCreate               Name = "mcp.create"
	MCPServersUpdate               Name = "mcp.update"
	MCPServersDelete               Name = "mcp.delete"
	mcpServersTest                 Name = "mcp.test"
	MCPServersReconnect            Name = "mcp.reconnect"
	MCPAuthorizationAttemptsCreate Name = "mcp.authorize"
	mcpAuthorizationAttemptsGet    Name = "mcp.authorization"
	MCPResourcesList               Name = "mcp.resources"
	MCPResourcesRead               Name = "mcp.readResource"
)

func registerMCP(r *Registry) {
	meta := func(name Name, goName string, kinds ...protocol.ProblemKind) MethodMeta {
		return MethodMeta{Name: name, GoName: goName, Errors: kinds, CapabilityRules: requires(protocol.FeatureMCP)}
	}
	r.query(MethodMeta{Name: hostExecutables, GoName: "ListExecutables", CapabilityRules: requires(protocol.FeatureMCP)}, (*handler).ListExecutables)
	r.query(meta(MCPServersList, "ListMCPServers"), (*handler).ListMCPServers)
	r.external[*protocol.MCPServer](meta(MCPServersCreate, "CreateMCPServer", protocol.ErrPluginRefused, protocol.ErrServerExists, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), directoryReplay((*handler).createMCPServer))
	r.external[*protocol.MCPServer](meta(MCPServersUpdate, "UpdateMCPServer", protocol.ErrPluginRefused, protocol.ErrNotFound, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), directoryReplay((*handler).updateMCPServer))
	r.external[*protocol.Removed](meta(MCPServersDelete, "DeleteMCPServer", protocol.ErrPluginRefused, protocol.ErrNotFound, protocol.ErrServerBusy), directoryReplay((*handler).deleteMCPServer))
	registerExternalCommand(r, meta(mcpServersTest, "TestMCPServer", protocol.ErrNotFound, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), (*handler).testMCPServer)
	r.command[*protocol.MCPServer](meta(MCPServersReconnect, "ReconnectMCPServer", protocol.ErrNotFound, protocol.ErrServerDisabled, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), atomicReplay((*handler).commitMCPReconnect))
	r.external[*protocol.MCPAuthorization](meta(MCPAuthorizationAttemptsCreate, "AuthorizeMCPServer", protocol.ErrPluginRefused, protocol.ErrNotFound, protocol.ErrAuthInProgress, protocol.ErrAuthUnsupported), (*handler).replayMCPAuthorization)
	r.query(meta(mcpAuthorizationAttemptsGet, "GetMCPAuthorization", protocol.ErrAuthExpired), (*handler).GetMCPAuthorization)
	r.query(meta(MCPResourcesList, "ListMCPResources", protocol.ErrNotFound, protocol.ErrServerDisabled, protocol.ErrServerBusy, protocol.ErrServerRefused), (*handler).ListMCPResources)
	r.query(meta(MCPResourcesRead, "ReadMCPResource", protocol.ErrNotFound, protocol.ErrServerDisabled, protocol.ErrServerBusy, protocol.ErrServerRefused), (*handler).ReadMCPResource)
}
