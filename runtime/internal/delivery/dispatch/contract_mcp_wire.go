package dispatch

import (
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/duration"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerMCPUnions(s *Shapes) {
	s.union(UnionSpec{Discriminator: "transport", GoType: typeOf[protocol.MCPConnectionWrite](), Variants: []VariantSpec{
		{Tag: string(protocol.MCPTransportHTTP), Required: []string{"url"}, Optional: []string{"headers", "authorization"}},
		{Tag: string(protocol.MCPTransportStdio), Required: []string{"executable", "args"}, Optional: []string{"env", "workspaceId"}},
	}})
	s.union(UnionSpec{Discriminator: "transport", GoType: typeOf[protocol.MCPConnection](), Variants: []VariantSpec{
		{Tag: string(protocol.MCPTransportHTTP), Required: []string{"url"}, Optional: []string{"headers", "authorization"}},
		{Tag: string(protocol.MCPTransportStdio), Required: []string{"executable"}, Optional: []string{"env", "workspaceId"}},
	}})
}

func registerMCPConditions(s *Shapes) {
	unavailable := []string{string(protocol.MCPServerAuthorizationRequired), string(protocol.MCPServerFailed)}
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.MCPStatus](), Rules: []ConditionalRule{
		{When: whenEquals("state", string(protocol.MCPServerReady)), Required: []string{"toolCount"}},
		{When: whenPresent("toolCount"), AllowedValues: []AllowedValueSet{{Field: "state", Values: []string{string(protocol.MCPServerReady)}}}},
		{When: whenEquals("state", string(protocol.MCPServerAuthorizationRequired)), Required: []string{"problem"}},
		{When: whenEquals("state", string(protocol.MCPServerFailed)), Required: []string{"problem"}},
		{When: whenPresent("problem"), AllowedValues: []AllowedValueSet{{Field: "state", Values: unavailable}}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.MCPServer](), Rules: []ConditionalRule{
		{When: whenEquals("origin", string(protocol.MCPOriginUser)), Forbidden: []string{"release"}},
		{When: whenEquals("origin", string(protocol.MCPOriginInstallation)), Required: []string{"release"}, Forbidden: []string{"currentAttemptId"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.UpdateMCPServerRequest](), Rules: []ConditionalRule{
		{RequiredAny: []string{"description", "enabled", "connection", "handshakeMs"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.TestMCPServerRequest](), Rules: []ConditionalRule{
		{RequiredAny: []string{"serverId", "draft"}},
		{When: whenPresent("serverId"), Required: []string{"version"}},
		{When: whenPresent("draft"), Forbidden: []string{"serverId", "version"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.MCPAuthDetail](), Rules: []ConditionalRule{
		{When: whenPresent("authorizationUrl"), AllowedValues: []AllowedValueSet{{Field: "attempt.state", Values: []string{string(protocol.MCPAuthorizationAuthorizing)}}}},
	}})
	rules := []ConditionalRule{
		{When: whenEquals("state", string(protocol.MCPAuthorizationPending)), Forbidden: []string{"finishedAt"}},
		{When: whenEquals("state", string(protocol.MCPAuthorizationAuthorizing)), Forbidden: []string{"finishedAt"}},
	}
	for _, state := range []protocol.MCPAuthorizationState{protocol.MCPAuthorizationConnected, protocol.MCPAuthorizationDenied, protocol.MCPAuthorizationExpired, protocol.MCPAuthorizationFailed, protocol.MCPAuthorizationCanceled} {
		rules = append(rules, ConditionalRule{When: whenEquals("state", string(state)), Required: []string{"finishedAt"}})
	}
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.MCPAuthorization](), Rules: rules})
}

func registerMCPValues(s *Shapes) {
	nonEmpty[protocol.WriteRef](s, "id", "version")
	nonEmpty[protocol.Executable](s, "id", "version", "label")
	nonEmpty[protocol.MCPConnectionWrite](s, "url", "workspaceId")
	nonEmpty[protocol.MCPConnection](s, "url", "workspaceId")
	nonEmpty[protocol.MCPServerTarget](s, "serverId", "version")
	nonEmpty[protocol.ListMCPServersRequest](s, "serverId")
	nonEmpty[protocol.TestMCPServerRequest](s, "serverId", "version")
	nonEmpty[protocol.ListMCPToolsRequest](s, "serverId")
	nonEmpty[protocol.ListMCPExposureRequest](s, "serverId")
	nonEmpty[protocol.MCPExposure](s, "version", "serverId", "toolId")
	nonEmpty[protocol.SetMCPToolExposureRequest](s, "version", "serverId", "toolId")
	nonEmpty[protocol.MCPAuthDetail](s, "authorizationUrl")
	serverName := mcpServerName("name")
	maxHandshake := FieldConstraint{Field: "handshakeMs", Kind: ConstraintMaximum, Limit: duration.MaxMilliseconds}
	positive := FieldConstraint{Field: "handshakeMs", Kind: ConstraintPositive}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPServerDraft](), Constraints: []FieldConstraint{serverName, positive, maxHandshake}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.UpdateMCPServerRequest](), Constraints: []FieldConstraint{positive, maxHandshake, {Field: "serverId", Kind: ConstraintNonEmpty}, {Field: "version", Kind: ConstraintNonEmpty}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPServer](), Constraints: []FieldConstraint{
		serverName, maxHandshake, {Field: "id", Kind: ConstraintNonEmpty}, {Field: "version", Kind: ConstraintNonEmpty}, {Field: "handshakeMs", Kind: ConstraintNonNegative},
		{Field: "currentAttemptId", Kind: ConstraintPattern, Value: mcpapp.AuthorizationAttemptIDPattern()},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPStatus](), Constraints: []FieldConstraint{
		{Field: "toolCount", Kind: ConstraintNonNegative}, {Field: "toolCount", Kind: ConstraintMaximum, Limit: mcpserver.MaxRemoteToolsPerServer},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPTool](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintNonEmpty}, {Field: "serverId", Kind: ConstraintNonEmpty},
		{Field: "name", Kind: ConstraintPattern, Value: mcpserver.RemoteToolNamePattern()},
		{Field: "modelName", Kind: ConstraintPattern, Value: tool.ModelNamePattern()},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPAuthorizationRequest](), Constraints: []FieldConstraint{{Field: "attemptId", Kind: ConstraintPattern, Value: mcpapp.AuthorizationAttemptIDPattern()}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPAuthorization](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintPattern, Value: mcpapp.AuthorizationAttemptIDPattern()},
		{Field: "version", Kind: ConstraintNonEmpty}, {Field: "serverId", Kind: ConstraintNonEmpty},
	}})
}

func mcpServerName(field string) FieldConstraint {
	return FieldConstraint{Field: field, Kind: ConstraintPattern, Value: identity.MCPServerNamePattern()}
}
