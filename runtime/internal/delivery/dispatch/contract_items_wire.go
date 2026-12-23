package dispatch

import (
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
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
		{Tag: string(protocol.BlockRestricted), Required: []string{"reason"}},
	}})
	s.union(UnionSpec{Discriminator: "type", GoType: typeOf[protocol.ItemBody](), Variants: []VariantSpec{
		{Tag: string(protocol.BodyMessage), Required: []string{"blocks"}, Optional: []string{"phase", "delivery", "summary"}},
		{Tag: string(protocol.BodyTool), Required: []string{"tool", "title", "target", "decisions", "childIds", "effects"}, Optional: []string{"arguments", "result", "structured", "resultRef", "problem"}},
		{Tag: string(protocol.BodyPrompt), Required: []string{"prompt", "decisions"}, Optional: []string{"plan", "result"}},
		{Tag: string(protocol.BodyNotice), Required: []string{"level", "code", "message"}, Optional: []string{"related"}},
		{Tag: string(protocol.BodyCompaction), Required: []string{"throughItemId", "reason"}, Optional: []string{"summary"}},
		{Tag: string(protocol.BodyDeferred), Required: []string{"reason", "content"}, Optional: []string{"preview"}},
		{Tag: string(protocol.BodyRestricted), Required: []string{"reason"}},
	}})

	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.QuestionField](),
		Variants: []VariantSpec{
			{Tag: string(protocol.QuestionFieldText), Required: []string{"prompt"}, Optional: []string{"header"}},
			{Tag: string(protocol.QuestionFieldChoice), Required: []string{"prompt", "options"}, Optional: []string{"header", "multiple", "allowCustom"}},
		},
	})
}

func registerItemConditions(s *Shapes) {
	byteLimit := FieldConstraint{Field: "itemBytes", Kind: ConstraintPositive}
	for _, request := range []reflect.Type{typeOf[protocol.ItemReadWindow](), typeOf[protocol.ListItemsRequest]()} {
		s.valueConstraint(FieldConstraintSpec{GoType: request, Constraints: []FieldConstraint{byteLimit}})
	}
	for _, request := range []reflect.Type{typeOf[protocol.GetSessionSnapshotRequest](), typeOf[protocol.WatchSessionRequest]()} {
		s.valueConstraint(FieldConstraintSpec{
			GoType:      request,
			Constraints: append(requiredResourceIdentity("sessionId"), byteLimit, FieldConstraint{Field: "itemLimit", Kind: ConstraintPositive}),
		})
	}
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
		{Field: "historyId", Kind: ConstraintNonEmpty},
		{Field: "revision", Kind: ConstraintNonEmpty},
		{Field: "ordinal", Kind: ConstraintNonEmpty},
		digest,
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Trace](), Constraints: []FieldConstraint{digest}})
}

func registerFeedbackValues(s *Shapes) {
	nonEmpty[protocol.Annotation](s, "id", "sessionId", "digest")
	nonEmpty[protocol.FeedbackRequest](s, "sessionId", "historyId", "digest")
}

func registerToolValues(s *Shapes) {
	nonEmpty[protocol.InspectToolRequest](s, "workspaceId")
	s.union(UnionSpec{Discriminator: "origin", GoType: typeOf[protocol.ToolID](), Variants: []VariantSpec{
		{Tag: string(protocol.ToolBuiltin), Required: []string{"name", "version", "fingerprint"}, AllowedValues: []AllowedValueSet{{Field: "name", Values: builtincontract.Name("").Values()}}},
		{Tag: string(protocol.ToolMCP), Required: []string{"name", "version", "fingerprint", "serverId"}},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ToolID](), Constraints: []FieldConstraint{
		{Field: "name", Kind: ConstraintNonEmpty}, {Field: "version", Kind: ConstraintNonEmpty}, {Field: "serverId", Kind: ConstraintNonEmpty}, {Field: "fingerprint", Kind: ConstraintPattern, Value: framevalue.DigestPattern()},
	}})
}
