package dispatch

import (
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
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
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.UpdateMCPServerRequest](), Rules: []ConditionalRule{
		{RequiredAny: []string{"description", "enabled", "connection", "handshakeMs"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.TestMCPServerRequest](), Rules: []ConditionalRule{
		{RequiredAny: []string{"server", "draft"}},
		{When: whenPresent("server"), Required: []string{"version"}},
		{When: whenPresent("draft"), Forbidden: []string{"server", "version"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.MCPResource](), Rules: []ConditionalRule{
		{RequiredAny: []string{"uri", "uriTemplate"}},
		{When: whenPresent("uriTemplate"), Forbidden: []string{"uri", "bytes"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.MCPResourceContent](), Rules: []ConditionalRule{
		{RequiredAny: []string{"text", "data"}},
		{When: whenPresent("text"), Forbidden: []string{"data"}},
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
	nonEmpty[protocol.MCPAuthDetail](s, "authorizationUrl")
	name, server := mcpServerName("name"), mcpServerName("server")
	version := FieldConstraint{Field: "version", Kind: ConstraintNonEmpty}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPServerTarget](), Constraints: []FieldConstraint{server, version}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListMCPServersRequest](), Constraints: []FieldConstraint{server}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.TestMCPServerRequest](), Constraints: []FieldConstraint{server, version}})
	nonEmpty[protocol.MCPResourceContent](s, "mediaType")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPResource](), Constraints: []FieldConstraint{
		{Field: "uri", Kind: ConstraintNonEmpty}, {Field: "uriTemplate", Kind: ConstraintNonEmpty}, wideField("bytes"),
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListMCPResourcesRequest](), Constraints: []FieldConstraint{server}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ReadMCPResourceRequest](), Constraints: []FieldConstraint{
		server, {Field: "uri", Kind: ConstraintNonEmpty},
	}})
	maxHandshake := FieldConstraint{Field: "handshakeMs", Kind: ConstraintMaximum, Limit: duration.MaxMilliseconds}
	positive := FieldConstraint{Field: "handshakeMs", Kind: ConstraintPositive}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPServerDraft](), Constraints: []FieldConstraint{name, positive, maxHandshake}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.UpdateMCPServerRequest](), Constraints: []FieldConstraint{server, version, positive, maxHandshake}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPServer](), Constraints: []FieldConstraint{
		name, version, maxHandshake, {Field: "handshakeMs", Kind: ConstraintNonNegative},
		{Field: "currentAttemptId", Kind: ConstraintPattern, Value: mcpapp.AuthorizationAttemptIDPattern()},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPStatus](), Constraints: []FieldConstraint{
		{Field: "toolCount", Kind: ConstraintNonNegative}, {Field: "toolCount", Kind: ConstraintMaximum, Limit: tool.MaxPerSource},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPAuthorizationRequest](), Constraints: []FieldConstraint{{Field: "attemptId", Kind: ConstraintPattern, Value: mcpapp.AuthorizationAttemptIDPattern()}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPAuthorization](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintPattern, Value: mcpapp.AuthorizationAttemptIDPattern()}, server, version,
	}})
}

func mcpServerName(field string) FieldConstraint {
	return FieldConstraint{Field: field, Kind: ConstraintPattern, Value: identity.MCPServerNamePattern()}
}
