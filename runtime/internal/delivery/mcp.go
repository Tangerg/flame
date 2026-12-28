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
)

func registerMCP(r *Registry) {
	meta := func(name Name, goName string, kinds ...protocol.ProblemKind) MethodMeta {
		return MethodMeta{Name: name, GoName: goName, Errors: kinds, CapabilityRules: requires(protocol.FeatureMCP)}
	}
	r.query(MethodMeta{Name: hostExecutables, GoName: "ListExecutables", CapabilityRules: requires(protocol.FeatureMCP)}, (*Handler).ListExecutables)
	r.query(meta(MCPServersList, "ListMCPServers"), (*Handler).ListMCPServers)
	r.external[*protocol.MCPServer](meta(MCPServersCreate, "CreateMCPServer", protocol.ErrPluginRefused, protocol.ErrServerExists, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), directoryReplay((*Handler).createMCPServer))
	r.external[*protocol.MCPServer](meta(MCPServersUpdate, "UpdateMCPServer", protocol.ErrPluginRefused, protocol.ErrNotFound, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), directoryReplay((*Handler).updateMCPServer))
	r.external[*protocol.Removed](meta(MCPServersDelete, "DeleteMCPServer", protocol.ErrPluginRefused, protocol.ErrNotFound, protocol.ErrServerBusy), directoryReplay((*Handler).deleteMCPServer))
	registerExternalCommand(r, meta(mcpServersTest, "TestMCPServer", protocol.ErrNotFound, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), (*Handler).testMCPServer)
	r.command[*protocol.MCPServer](meta(MCPServersReconnect, "ReconnectMCPServer", protocol.ErrNotFound, protocol.ErrServerDisabled, protocol.ErrLaunchForbidden, protocol.ErrSecretInvalid, protocol.ErrEndpointForbidden), atomicReplay((*Handler).commitMCPReconnect))
	r.external[*protocol.MCPAuthorization](meta(MCPAuthorizationAttemptsCreate, "AuthorizeMCPServer", protocol.ErrPluginRefused, protocol.ErrNotFound, protocol.ErrAuthInProgress, protocol.ErrAuthUnsupported), (*Handler).replayMCPAuthorization)
	r.query(meta(mcpAuthorizationAttemptsGet, "GetMCPAuthorization", protocol.ErrAuthExpired), (*Handler).GetMCPAuthorization)
}
