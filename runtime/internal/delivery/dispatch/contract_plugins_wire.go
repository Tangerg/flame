package dispatch

import (
	"reflect"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func registerPluginTerminalConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.PluginTerminalView](), Rules: []ConditionalRule{
		{RequiredAny: []string{"list", "hostAction"}},
		{When: whenPresent("list"), Forbidden: []string{"hostAction"}},
		{When: whenPresent("hostAction"), Forbidden: []string{"list"}},
		{When: whenEquals("hostAction", string(extension.TerminalRecordFeedback)), Required: []string{"contributionId"}},
		{When: whenEquals("hostAction", string(extension.TerminalImportSession)), Forbidden: []string{"contributionId"}},
		{When: whenEquals("hostAction", string(extension.TerminalExportSession)), Forbidden: []string{"contributionId"}},
		{When: whenEquals("hostAction", string(extension.TerminalShowContext)), Forbidden: []string{"contributionId"}},
		{When: whenEquals("hostAction", string(extension.TerminalCompactSession)), Forbidden: []string{"contributionId"}},
	}})
	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.PluginTerminalBinding](),
		Rules: []ConditionalRule{
			{When: whenEquals("source", string(extension.TerminalBindingValue)), Required: []string{"value"}, Forbidden: []string{"field", "context", "form"}},
			{When: whenEquals("source", string(extension.TerminalBindingRow)), Required: []string{"field"}, Forbidden: []string{"value", "context", "form"}},
			{When: whenEquals("source", string(extension.TerminalBindingContext)), Required: []string{"context"}, Forbidden: []string{"value", "field", "form"}},
			{When: whenEquals("source", string(extension.TerminalBindingForm)), Required: []string{"form"}, Forbidden: []string{"value", "field", "context"}},
		},
	})
	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.PluginTerminalFormField](),
		Rules: []ConditionalRule{
			{When: whenEquals("kind", string(extension.TerminalFormChoice)), Required: []string{"options"}},
			{When: whenEquals("kind", string(extension.TerminalFormWorkspace)), Required: []string{"default"}},
		},
	})
}

func registerPluginUnions(s *Shapes) {
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.PackageSource](), Variants: []VariantSpec{
		{Tag: string(protocol.PackageCatalog), Required: []string{"catalogId", "entryId", "sha256"}},
		{Tag: string(protocol.PackageUpload), Required: []string{"ref", "sha256"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ConfigurePluginRequest](), Rules: []ConditionalRule{{RequiredAny: []string{"inputs", "skills"}}}})

	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ResolveBindingsRequest](), Rules: []ConditionalRule{
		{When: whenEquals("kind", string(protocol.BindingRequirements)), Required: []string{"owner"}, Forbidden: []string{"contract"}},
		{When: whenEquals("kind", string(protocol.BindingComposition)), Required: []string{"contract"}, Forbidden: []string{"owner"}},
	}})
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.PluginRendererSelector](), Variants: []VariantSpec{
		{Tag: string(extension.RendererBuiltInTool), Required: []string{"name"}},
		{Tag: string(extension.RendererPluginTool), Required: []string{"name"}},
		{Tag: string(extension.RendererResultShape), Required: []string{"shape"}},
		{Tag: string(extension.RendererFileExtension), Required: []string{"name"}},
		{Tag: string(extension.RendererMarkdownFence), Required: []string{"name"}},
	}})
	s.union(UnionSpec{Discriminator: "state", GoType: typeOf[protocol.PluginInputState](), Variants: []VariantSpec{
		{Tag: string(protocol.PluginInputUnset)},
		{Tag: string(protocol.PluginInputConfigured)},
		{Tag: string(protocol.PluginInputValue), Required: []string{"value"}},
	}})

}

func installationID(field string) []FieldConstraint {
	var rules []FieldConstraint
	for _, pattern := range identity.InstallationIDPatterns() {
		rules = append(rules, FieldConstraint{Field: field, Kind: ConstraintPattern, Value: pattern})
	}
	return rules
}

func registerPluginValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PluginChunk](), Constraints: []FieldConstraint{wideField("seq")}})

	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.OpenRealmRequest](), Constraints: []FieldConstraint{{Field: "resumeToken", Kind: ConstraintNonEmpty}, {Field: "resumeRealmId", Kind: ConstraintNonEmpty}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.AcquireComponentRequest](), Constraints: []FieldConstraint{{Field: "realmId", Kind: ConstraintNonEmpty}, {Field: "componentId", Kind: ConstraintPattern, Value: identity.DeclarationIDPattern}, {Field: "parentUseId", Kind: ConstraintNonEmpty}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PluginBrowserCommandID](), Constraints: []FieldConstraint{{Field: "turn", Kind: ConstraintPositive}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SealRealmRequest](), Constraints: []FieldConstraint{{Field: "realmId", Kind: ConstraintNonEmpty}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.RealmOpened](), Constraints: []FieldConstraint{{Field: "credential", Kind: ConstraintNonEmpty}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Realm](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintNonEmpty}, {Field: "protocol", Kind: ConstraintNonEmpty}, {Field: "controlEndpoint", Kind: ConstraintNonEmpty},
		{Field: "maximumMessageBytes", Kind: ConstraintPositive}, {Field: "preparationCapacity", Kind: ConstraintPositive},
	}})
	s.union(UnionSpec{Discriminator: "scope", GoType: typeOf[protocol.ComponentContext](), Variants: []VariantSpec{
		{Tag: string(extension.ComponentScopeClient), Required: []string{"clientId"}},
		{Tag: string(extension.ComponentScopeInstallation), Required: []string{"installationId"}},
		{Tag: string(extension.ComponentScopeWorkspace), Required: []string{"workspaceId"}},
		{Tag: string(extension.ComponentScopeFile), Required: []string{"workspaceId", "path", "version"}},
		{Tag: string(extension.ComponentScopeSession), Required: []string{"sessionId", "historyId"}},
		{Tag: string(extension.ComponentScopeToolResult), Required: []string{"sessionId", "historyId", "itemId"}},
	}})
	installation := installationID("installationId")
	contextFields := slices.Clone(installation)
	for _, name := range []string{"workspaceId", "sessionId", "historyId", "itemId", "version", "clientId", "path"} {
		contextFields = append(contextFields, FieldConstraint{Field: name, Kind: ConstraintNonEmpty})
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ComponentContext](), Constraints: contextFields})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PluginClientComponent](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintPattern, Value: identity.DeclarationIDPattern},
		{Field: "contributionId", Kind: ConstraintPattern, Value: identity.DeclarationIDPattern},
		{Field: "material", Kind: ConstraintPattern, Value: identity.DeclarationIDPattern},
		{Field: "settingsIntent", Kind: ConstraintPattern, Value: identity.DeclarationIDPattern},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PluginTerminalView](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintPattern, Value: identity.DeclarationIDPattern},
		{Field: "contributionId", Kind: ConstraintPattern, Value: identity.DeclarationIDPattern},
		{Field: "title", Kind: ConstraintNonEmpty},
		{Field: "title", Kind: ConstraintMaxLength, Limit: plugin.MaxPresentationTitleBytes},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PluginTerminalAction](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintPattern, Value: identity.DeclarationIDPattern},
		{Field: "title", Kind: ConstraintNonEmpty},
		{Field: "title", Kind: ConstraintMaxLength, Limit: plugin.MaxPresentationTitleBytes},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PluginAssetRequest](), Constraints: []FieldConstraint{{Field: "componentId", Kind: ConstraintPattern, Value: identity.DeclarationIDPattern}}})
	declared := func(field string) FieldConstraint {
		return FieldConstraint{Field: field, Kind: ConstraintPattern, Value: identity.DeclarationIDPattern}
	}
	nonEmpty := func(field string) FieldConstraint { return FieldConstraint{Field: field, Kind: ConstraintNonEmpty} }
	localeTag := []FieldConstraint{nonEmpty("tag"), {Field: "tag", Kind: ConstraintMaxLength, Limit: plugin.MaxLocaleTagBytes}}
	title := []FieldConstraint{nonEmpty("title"), {Field: "title", Kind: ConstraintMaxLength, Limit: plugin.MaxPresentationTitleBytes}}
	for _, spec := range []FieldConstraintSpec{
		{GoType: typeOf[protocol.ReadPluginLocaleRequest](), Constraints: localeTag},
		{GoType: typeOf[protocol.PluginLabel](), Constraints: []FieldConstraint{nonEmpty("title")}},
		{GoType: typeOf[protocol.PluginLocale](), Constraints: slices.Concat(localeTag, title)},
		{GoType: typeOf[protocol.PluginPoint](), Constraints: []FieldConstraint{nonEmpty("contract"), declared("id")}},
		{GoType: typeOf[protocol.PluginPointValue](), Constraints: []FieldConstraint{nonEmpty("contract"), declared("id")}},
		{GoType: typeOf[protocol.ResolvePluginPointRequest](), Constraints: []FieldConstraint{declared("pointId"), nonEmpty("target.scope"), nonEmpty("target.reference")}},
		{GoType: typeOf[protocol.ComponentRef](), Constraints: []FieldConstraint{declared("componentId"), {Field: "contextDigest", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}}},
		{GoType: typeOf[protocol.ReleaseID](), Constraints: slices.Concat(installation, []FieldConstraint{{Field: "release", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}})},
		{GoType: typeOf[protocol.PluginInstallation](), Constraints: slices.Concat(installationID("id"), []FieldConstraint{{Field: "distributionDigest", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}})},
		{GoType: typeOf[protocol.BindingChoice](), Constraints: slices.Concat(installation, []FieldConstraint{declared("contributionId"), {Field: "contractDigest", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}})},
		{GoType: typeOf[protocol.Source](), Constraints: slices.Concat(installation, []FieldConstraint{declared("contributionId"), nonEmpty("contract"), {Field: "contractDigest", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}, {Field: "release", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}})},
		{GoType: typeOf[protocol.PluginRequirement](), Constraints: []FieldConstraint{declared("id"), nonEmpty("contract")}},
		{GoType: typeOf[protocol.Dependency](), Constraints: []FieldConstraint{declared("id")}},
	} {
		s.valueConstraint(spec)
	}

	for _, shape := range []reflect.Type{typeOf[protocol.InvocationTarget](), typeOf[protocol.CallPluginRequest](), typeOf[protocol.PluginStart]()} {
		s.valueConstraint(FieldConstraintSpec{GoType: shape, Constraints: []FieldConstraint{
			nonEmpty("operation"), {Field: "operation", Kind: ConstraintIdentity}, {Field: "operation", Kind: ConstraintMaxLength, Limit: plugin.MaximumCommandTextCharacters},
			nonEmpty("target.scope"), nonEmpty("target.reference"), {Field: "target.reference", Kind: ConstraintIdentity},
		}})
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PluginCallFailure](), Constraints: []FieldConstraint{
		{Field: "code", Kind: ConstraintNonEmpty},
		{Field: "code", Kind: ConstraintMaxLength, Limit: protocol.MaximumPluginFailureCodeCharacters},
	}})

	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.PluginReply](), Rules: []ConditionalRule{
		{RequiredAny: []string{"value", "failure", "decision"}},
		{When: whenEquals("kind", "query"), Forbidden: []string{"decision"}},
		{When: whenEquals("kind", "command"), Required: []string{"decision"}, Forbidden: []string{"value", "failure"}},
		{When: whenPresent("value"), Forbidden: []string{"failure"}},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PluginContribution](), Constraints: []FieldConstraint{declared("id")}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PluginRendererSelector](), Constraints: []FieldConstraint{nonEmpty("name"), {Field: "name", Kind: ConstraintMaxLength, Limit: plugin.MaxRendererSelectorNameBytes}}})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.PluginThemeColors](),
		Constraints: []FieldConstraint{
			{Field: "background", Kind: ConstraintPattern, Value: plugin.ThemeColorPattern()},
			{Field: "foreground", Kind: ConstraintPattern, Value: plugin.ThemeColorPattern()},
			{Field: "accent", Kind: ConstraintPattern, Value: plugin.ThemeColorPattern()},
			{Field: "muted", Kind: ConstraintPattern, Value: plugin.ThemeColorPattern()},
			{Field: "border", Kind: ConstraintPattern, Value: plugin.ThemeColorPattern()},
		},
	})
	for _, shape := range []reflect.Type{typeOf[protocol.Role](), typeOf[protocol.ChooseRoleRequest](), typeOf[protocol.ListRolesRequest]()} {
		constraints := []FieldConstraint{nonEmpty("role"), {Field: "role", Kind: ConstraintMaxLength, Limit: plugin.MaximumRoleCharacters}}
		if shape != typeOf[protocol.ListRolesRequest]() {
			constraints = append(constraints, nonEmpty("version"))
		}
		s.valueConstraint(FieldConstraintSpec{GoType: shape, Constraints: constraints})
	}
	for _, shape := range []reflect.Type{typeOf[protocol.Composition](), typeOf[protocol.ComposeRequest]()} {
		s.valueConstraint(FieldConstraintSpec{GoType: shape, Constraints: []FieldConstraint{nonEmpty("contract"), nonEmpty("version")}})
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListCompositionsRequest](), Constraints: []FieldConstraint{nonEmpty("contract")}})

	for _, shape := range []reflect.Type{typeOf[protocol.StagePluginRequest](), typeOf[protocol.UninstallPluginRequest](), typeOf[protocol.SelectPluginRequest](), typeOf[protocol.SetPluginEnablementRequest](), typeOf[protocol.ConfigurePluginRequest](), typeOf[protocol.SetPluginManagementRequest](), typeOf[protocol.SetPluginReleaseTrackingRequest]()} {
		constraints := append(slices.Clone(installation), nonEmpty("version"))
		if shape != typeOf[protocol.StagePluginRequest]() && shape != typeOf[protocol.UninstallPluginRequest]() {
			constraints = append(constraints, FieldConstraint{Field: "release", Kind: ConstraintPattern, Value: framevalue.DigestPattern()})
		}
		s.valueConstraint(FieldConstraintSpec{GoType: shape, Constraints: constraints})
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.BackendStatus](), Constraints: installation})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.RestartBackendRequest](), Constraints: installation})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PackageSource](), Constraints: []FieldConstraint{nonEmpty("catalogId"), nonEmpty("entryId"), nonEmpty("ref"), {Field: "sha256", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListRetentionRequest](), Constraints: append(installation, nonEmpty("realmId"))})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListPluginsRequest](), Constraints: installation})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListPluginCatalogRequest](), Constraints: []FieldConstraint{nonEmpty("catalogId")}})
}
