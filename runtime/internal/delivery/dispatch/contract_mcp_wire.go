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
	s.union(UnionSpec{Discriminator: "type", GoType: typeOf[protocol.MCPOrigin](), Variants: []VariantSpec{
		{Tag: string(protocol.MCPOriginUser)},
		{Tag: string(protocol.MCPOriginInstallation), Required: []string{"installationId"}},
	}})
	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.MCPConnection](),
		Variants: []VariantSpec{
			{Tag: string(protocol.MCPTransportStreamableHTTP), Required: []string{"url"}, Optional: []string{"authorizationMasked", "headersMasked"}},
			{Tag: string(protocol.MCPTransportStdio), Required: []string{"command"}, Optional: []string{"args", "envMasked", "dir"}},
		},
	})
	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.MCPConnectionInput](),
		Variants: []VariantSpec{
			{Tag: string(protocol.MCPTransportStreamableHTTP), Required: []string{"url"}, Optional: []string{"authorization", "headers"}},
			{Tag: string(protocol.MCPTransportStdio), Required: []string{"command"}, Optional: []string{"args", "env", "dir"}},
		},
	})
	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.MCPAuthorizationChange](),
		Variants: []VariantSpec{
			{Tag: string(protocol.MCPSecretSet), Required: []string{"value"}},
			{Tag: string(protocol.MCPSecretClear)},
		},
	})
	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.MCPHeadersChange](),
		Variants: []VariantSpec{
			{Tag: string(protocol.MCPSecretSet), Required: []string{"value"}},
			{Tag: string(protocol.MCPSecretClear)},
		},
	})
	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.MCPEnvironmentChange](),
		Variants: []VariantSpec{
			{Tag: string(protocol.MCPSecretSet), Required: []string{"value"}},
			{Tag: string(protocol.MCPSecretClear)},
		},
	})
	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.MCPServerState](),
		Variants: []VariantSpec{
			{Tag: string(protocol.MCPServerDisabled)},
			{Tag: string(protocol.MCPServerDisconnected)},
			{Tag: string(protocol.MCPServerConnecting)},
			{Tag: string(protocol.MCPServerConnected), Required: []string{"toolCount"}},
			{Tag: string(protocol.MCPServerFailed), Required: []string{"error"}, AllowedValues: allowedMCPStatusProblems(protocol.MCPStatusConfigurationFailed, protocol.MCPStatusDialFailed, protocol.MCPStatusToolDiscoveryFailed, protocol.MCPStatusAuthorizationFailed)},
			{Tag: string(protocol.MCPServerNeedsAuth), Required: []string{"error"}, AllowedValues: allowedMCPStatusProblems(protocol.MCPStatusAuthorizationRequired)},
		},
	})
	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.MCPAuthorizationAttemptStatus](),
		Variants: []VariantSpec{
			{Tag: string(protocol.MCPAuthorizationAttemptPending)},
			{Tag: string(protocol.MCPAuthorizationAttemptSucceeded)},
			{Tag: string(protocol.MCPAuthorizationAttemptFailed), Required: []string{"error"}, AllowedValues: allowedMCPStatusProblems(protocol.MCPStatusAuthorizationFailed)},
			{Tag: string(protocol.MCPAuthorizationAttemptCanceled)},
			{Tag: string(protocol.MCPAuthorizationAttemptUnconfirmed)},
		},
	})
}

func registerMCPConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.MCPServer](),
		Rules:  mcpRevisionRules("id.origin.type", "revision"),
	})
	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.MCPDirectoryTarget](),
		Rules:  mcpRevisionRules("server.origin.type", "expectedRevision"),
	})
	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.MCPAuthorizationAttempt](),
		Rules: []ConditionalRule{{
			Required: []string{"createdAt"},
		}, {
			When:      whenEquals("status.type", string(protocol.MCPAuthorizationAttemptPending)),
			Forbidden: []string{"finishedAt"},
		}, {
			When:     whenEquals("status.type", string(protocol.MCPAuthorizationAttemptSucceeded)),
			Required: []string{"finishedAt"},
		}, {
			When:     whenEquals("status.type", string(protocol.MCPAuthorizationAttemptFailed)),
			Required: []string{"finishedAt"},
		}, {
			When:     whenEquals("status.type", string(protocol.MCPAuthorizationAttemptUnconfirmed)),
			Required: []string{"finishedAt"},
		}, {
			When:     whenEquals("status.type", string(protocol.MCPAuthorizationAttemptCanceled)),
			Required: []string{"finishedAt"},
		}},
	})
}

func mcpRevisionRules(origin, revision string) []ConditionalRule {
	return []ConditionalRule{
		{When: whenEquals(origin, string(protocol.MCPOriginUser)), Required: []string{revision}},
		{When: whenEquals(origin, string(protocol.MCPOriginInstallation)), Forbidden: []string{revision}},
	}
}

func registerMCPValues(s *Shapes) {
	handshake := []FieldConstraint{
		{Field: "handshakeSeconds", Kind: ConstraintNonNegative},
		{Field: "handshakeSeconds", Kind: ConstraintMaximum, Limit: duration.MaxSeconds},
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPServer](), Constraints: append(requiredResourceIdentity("revision"), handshake...)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.UpdateMCPServerRequest](), Constraints: handshake})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPDirectoryTarget](), Constraints: requiredResourceIdentity("expectedRevision")})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.MCPOrigin](),
		Constraints: []FieldConstraint{{Field: "installationId", Kind: ConstraintPattern, Value: identity.InstallationIDPattern()}},
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPServerID](), Constraints: mcpServerName("name")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MCPToolExposure](), Constraints: mcpRemoteToolItems("disabledTools")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SetMCPToolExposureRequest](), Constraints: mcpRemoteToolIdentity()})

	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.MCPServerState](),
		Constraints: []FieldConstraint{
			{Field: "toolCount", Kind: ConstraintNonNegative},
			{Field: "toolCount", Kind: ConstraintMaximum, Limit: mcpserver.MaxRemoteToolsPerServer},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.MCPTool](),
		Constraints: append(mcpRemoteToolIdentity(), FieldConstraint{Field: "modelName", Kind: ConstraintPattern, Value: tool.ModelNamePattern()}),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.MCPAuthorizationAttemptRef](),
		Constraints: []FieldConstraint{{
			Field: "attemptId", Kind: ConstraintPattern, Value: mcpapp.AuthorizationAttemptIDPattern(),
		}},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.MCPAuthorizationAttempt](),
		Constraints: []FieldConstraint{
			{Field: "id", Kind: ConstraintPattern, Value: mcpapp.AuthorizationAttemptIDPattern()},
		},
	})
	nonEmpty[protocol.MCPConnection](s, "url", "command")
	nonEmpty[protocol.MCPConnectionInput](s, "url", "command")
	nonEmpty[protocol.MCPAuthorizationChange](s, "value")
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.MCPHeadersChange](),
		Constraints: []FieldConstraint{
			{Field: "value", Kind: ConstraintNonEmptyProperties},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.MCPEnvironmentChange](),
		Constraints: []FieldConstraint{
			{Field: "value", Kind: ConstraintNonEmptyProperties},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.MCPServerCandidate](),
		Constraints: append(mcpServerName("name"), handshake...),
	})
}

func mcpServerName(field string) []FieldConstraint {
	return []FieldConstraint{{Field: field, Kind: ConstraintPattern, Value: identity.MCPServerNamePattern()}}
}

func mcpRemoteToolIdentity() []FieldConstraint {
	return []FieldConstraint{{Field: "name", Kind: ConstraintPattern, Value: mcpserver.RemoteToolNamePattern()}}
}

func mcpRemoteToolItems(field string) []FieldConstraint {
	return []FieldConstraint{
		{Field: field, Kind: ConstraintMaxItems, Limit: mcpserver.MaxRemoteToolsPerServer},
		{Field: field, Kind: ConstraintUniqueItems},
		{Field: field, Kind: ConstraintPatternItems, Value: mcpserver.RemoteToolNamePattern()},
	}
}
