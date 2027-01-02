package dispatch

import (
	"slices"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func registerItemUnions(s *Shapes) {
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.InputBlock](), Variants: []VariantSpec{
		{Tag: string(protocol.InputText), Required: []string{"text"}},
		{Tag: string(protocol.InputImage), Required: []string{"ref", "sha256"}, Optional: []string{"alt"}},
		{Tag: string(protocol.InputAttachment), Required: []string{"ref", "sha256"}},
	}})
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.Block](), Variants: []VariantSpec{
		{Tag: string(protocol.BlockText), Required: []string{"text"}},
		{Tag: string(protocol.BlockImage), Required: []string{"content"}, Optional: []string{"label"}},
		{Tag: string(protocol.BlockAttachment), Required: []string{"content"}, Optional: []string{"label"}},
		{Tag: string(protocol.BlockLink), Required: []string{"url", "label"}},
		{Tag: string(protocol.BlockExcerpt), Required: []string{"text", "content"}},
		{Tag: string(protocol.BlockRestricted)},
	}})
	s.union(UnionSpec{Discriminator: "type", GoType: typeOf[protocol.ItemBody](), Variants: []VariantSpec{
		{Tag: string(protocol.BodyMessage), Required: []string{"blocks"}, Optional: []string{"phase", "delivery"}},
		{Tag: string(protocol.BodyTool), Required: []string{"tool", "childIds", "effects"}, Optional: []string{"title", "target", "arguments", "editedArguments", "result", "structured", "resultRef", "problem", "resolution"}},
		{Tag: string(protocol.BodyQuestion), Required: []string{"fields"}, Optional: []string{"asker", "resolution"}},
		{Tag: string(protocol.BodyPlanReview), Required: []string{"plan"}, Optional: []string{"resolution"}},
		{Tag: string(protocol.BodyCompaction), Required: []string{"summary"}},
		{Tag: string(protocol.BodyDeferred), Required: []string{"content"}},
		{Tag: string(protocol.BodyRestricted)},
	}})
}

func registerItemConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ItemBody](), Rules: []ConditionalRule{
		{When: whenPresent("resultRef"), Forbidden: []string{"structured"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ResultRecord](), Rules: []ConditionalRule{
		{When: whenPresent("content"), Forbidden: []string{"structured"}},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ItemReadWindow](), Constraints: []FieldConstraint{{Field: "itemBytes", Kind: ConstraintPositive}}})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.ListItemsRequest](),
		Constraints: append(resourceIDs("runId"), wideField("afterOrdinal")),
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ResultOriginsRequest](), Constraints: []FieldConstraint{
		{Field: "invocationIds", Kind: ConstraintNonEmptyItems},
		{Field: "invocationIds", Kind: ConstraintMaxItems, Limit: pagination.MaximumPageSize},
		{Field: "invocationIds", Kind: ConstraintIdentityItems},
		{Field: "invocationIds", Kind: ConstraintMaxItemLength, Limit: identity.MaximumResourceCharacters},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListResultsRequest](), Constraints: resourceIDs("sessionId", "historyId", "runId")})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ListResultsRequest](), Rules: []ConditionalRule{
		{When: whenPresent("historyId"), Required: []string{"sessionId"}},
		{When: whenPresent("runId"), Required: []string{"sessionId"}},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListTrajectoryRequest](), Constraints: resourceIDs("runId", "itemId")})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ListTrajectoryRequest](), Rules: []ConditionalRule{
		{When: []delivery.FieldCondition{{Field: "includeChildren", Operator: delivery.OperatorTrue}}, Required: []string{"runId"}},
	}})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.GetSessionSnapshotRequest](),
		Constraints: append(resourceIDs("sessionId", "rootRunId"), FieldConstraint{Field: "itemLimit", Kind: ConstraintPositive}),
	})
	rules := []ConditionalRule{}
	for _, state := range []protocol.ItemState{protocol.ItemOpen, protocol.ItemSettled, protocol.ItemFailed, protocol.ItemCanceled} {
		rule := ConditionalRule{When: []delivery.FieldCondition{{Field: "state", Operator: delivery.OperatorEquals, Value: string(state)}}}
		if state == protocol.ItemOpen {
			rule.Forbidden = []string{"finishedAt"}
		} else {
			rule.Required = []string{"finishedAt"}
		}
		rules = append(rules, rule)
	}
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Item](), Rules: rules})
	digest := FieldConstraint{Field: "evidenceDigest", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Item](), Constraints: []FieldConstraint{
		{Field: "revision", Kind: ConstraintNonEmpty},
		{Field: "ordinal", Kind: ConstraintNonEmpty},
		digest,
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Trace](), Constraints: []FieldConstraint{digest}})
}

func registerFeedbackValues(s *Shapes) {
	nonEmpty[protocol.Annotation](s, "id", "sessionId", "digest")
	nonEmpty[protocol.FeedbackRequest](s, "digest")
}

func registerToolValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListToolsRequest](), Constraints: resourceIDs("workspaceId", "sessionId")})
	nonEmpty[protocol.InspectToolRequest](s, "workspaceId")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Tool](), Constraints: []FieldConstraint{
		{Field: "name", Kind: ConstraintPattern, Value: tool.ModelNamePattern()},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ToolSwitch](), Rules: []ConditionalRule{
		{AllowedValues: []AllowedValueSet{{Field: "tool.origin", Values: []string{string(protocol.ToolPlugin), string(protocol.ToolMCP)}}}},
	}})
	s.union(UnionSpec{Discriminator: "origin", GoType: typeOf[protocol.ToolID](), Variants: []VariantSpec{
		{Tag: string(protocol.ToolBuiltin), Required: []string{"name", "fingerprint"}, AllowedValues: []AllowedValueSet{{Field: "name", Values: builtin.Name("").JSONSchemaEnum()}}},
		{Tag: string(protocol.ToolPlugin), Required: []string{"installationId", "name", "fingerprint"}},
		{Tag: string(protocol.ToolMCP), Required: []string{"server", "name", "fingerprint"}},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ToolID](), Constraints: slices.Concat(installationID("installationId"), []FieldConstraint{
		mcpServerName("server"),
		{Field: "name", Kind: ConstraintNonEmpty}, {Field: "fingerprint", Kind: ConstraintPattern, Value: framevalue.DigestPattern()},
	})})
}
