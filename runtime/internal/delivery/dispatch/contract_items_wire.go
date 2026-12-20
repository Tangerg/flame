package dispatch

import (
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/duration"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerTranscriptItemUnions(s *Shapes) {
	itemIdentityFields := []string{"id", "runId", "status"}
	createdItemFields := slices.Concat(itemIdentityFields, []string{"createdAt"})
	toolItemFields := slices.Concat(itemIdentityFields, []string{"startedAt"})
	messagePayload := []string{"phase", "content"}
	reasoningText := []string{"text"}
	terminal := allowedItemStatuses(protocol.ItemStatusCompleted, protocol.ItemStatusIncomplete)
	complete := allowedItemStatuses(protocol.ItemStatusCompleted)
	archive := []VariantSpec{
		{Tag: string(protocol.ItemTypeUserMessage), Required: slices.Concat(createdItemFields, []string{"inputOrigin", "input"}), AllowedValues: complete},
		{Tag: string(protocol.ItemTypeAgentMessage), Required: slices.Concat(createdItemFields, messagePayload), AllowedValues: terminal},
		{Tag: string(protocol.ItemTypeReasoning), Required: slices.Concat(createdItemFields, reasoningText), Optional: []string{"redacted"}, AllowedValues: terminal},
		{Tag: string(protocol.ItemTypeQuestion), Required: slices.Concat(createdItemFields, []string{"question"}), Optional: []string{"decision"}, AllowedValues: complete},
		{Tag: string(protocol.ItemTypeToolCall), Required: slices.Concat(toolItemFields, []string{"tool"}), Optional: []string{"finishedAt", "durationMillis", "safetyClass", "decision", "error"}, AllowedValues: slices.Concat(terminal, allowedArtifactProblemTypes(
			protocol.ArtifactProblemInternalError, protocol.ArtifactProblemToolRejected, protocol.ArtifactProblemToolFailed,
			protocol.ArtifactProblemChildRunCanceled, protocol.ArtifactProblemToolCanceled,
		))},
		{Tag: string(protocol.ItemTypeCompaction), Required: slices.Concat(createdItemFields, []string{"summary"}), Optional: []string{"droppedMessages"}, AllowedValues: complete},
	}
	s.union(UnionSpec{Discriminator: "type", GoType: typeOf[protocol.ArtifactItem](), Variants: archive})
}

func registerItemUnions(s *Shapes) {
	registerTranscriptItemUnions(s)

	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.CapabilityRequirement](),
		Variants: []VariantSpec{
			{Tag: string(protocol.RequirementFeature), Required: []string{"name"}},
			{Tag: string(protocol.RequirementInterruptType), Required: []string{"name"}},
			{Tag: string(protocol.RequirementRuntimeTopic), Required: []string{"name"}},
		},
	})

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
	registerContentBlocks(s, typeOf[protocol.ArtifactInput]())
	registerContentBlocks(s, typeOf[protocol.ContentBlock](), "citations")

	s.union(UnionSpec{Discriminator: "type",
		GoType: typeOf[protocol.QuestionField](),
		Variants: []VariantSpec{
			{Tag: string(protocol.QuestionFieldText), Required: []string{"prompt"}, Optional: []string{"header"}},
			{Tag: string(protocol.QuestionFieldChoice), Required: []string{"prompt", "options"}, Optional: []string{"header", "multiple", "allowCustom"}},
		},
	})
}

func registerContentBlocks(s *Shapes, typ reflect.Type, textOptional ...string) {
	s.union(UnionSpec{Discriminator: "type",
		GoType: typ,
		Variants: []VariantSpec{
			{Tag: string(protocol.ContentBlockText), Required: []string{"text"}, Optional: textOptional},
			{Tag: string(protocol.ContentBlockImage), Required: []string{"mime", "data"}, Optional: []string{"label", "name"}},
			{Tag: string(protocol.ContentBlockAttachment), Required: []string{"mime", "data"}, Optional: []string{"name"}},
			{Tag: string(protocol.ContentBlockReference), Required: []string{"label", "text"}},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typ,
		Constraints: []FieldConstraint{
			{Field: "text", Kind: ConstraintPattern, Value: `\S`},
			{Field: "mime", Kind: ConstraintPattern, Value: `^[^/]+/[^/]+`},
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
	nonEmpty[protocol.SessionView](s, "cursor")
	nonEmpty[protocol.ViewChange](s, "previous", "cursor")
	terminalToolRules := []ConditionalRule{{
		When: []delivery.FieldCondition{
			{Field: "type", Operator: delivery.OperatorEquals, Value: string(protocol.ItemTypeToolCall)},
			{Field: "status", Operator: delivery.OperatorEquals, Value: string(protocol.ItemStatusCompleted)},
		},
		Required:  []string{"finishedAt", "durationMillis"},
		Forbidden: []string{"error"},
	}, {
		When: []delivery.FieldCondition{
			{Field: "type", Operator: delivery.OperatorEquals, Value: string(protocol.ItemTypeToolCall)},
			{Field: "status", Operator: delivery.OperatorEquals, Value: string(protocol.ItemStatusIncomplete)},
		},
		Required: []string{"finishedAt"},
	}}
	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.ArtifactItem](),
		Rules:  terminalToolRules,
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
	nonEmpty[protocol.Item](s, "historyId", "revision", "ordinal")
}

func builtInNames() []string {
	names := make([]string, 0, len(builtincontract.Names()))
	for _, name := range builtincontract.Names() {
		names = append(names, string(name))
	}
	return names
}

func registerToolRefUnion(s *Shapes) {
	s.union(UnionSpec{Discriminator: "type", GoType: typeOf[protocol.ToolRef](), Variants: []VariantSpec{
		{Tag: string(protocol.ToolRefBuiltIn), Required: []string{"name"}, AllowedValues: []AllowedValueSet{{Field: "name", Values: builtInNames()}}},
		{Tag: string(protocol.ToolRefMCP), Required: []string{"server", "name"}},
	}})

}

func registerFeedbackValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.SessionAnnotation](),
		Constraints: append(append(resourceIdentity("sessionId"), resourceIdentity("runId")...), resourceIdentity("itemId")...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.FeedbackRequest](),
		Constraints: append(
			append(append(resourceIdentity("sessionId"), resourceIdentity("runId")...), resourceIdentity("itemId")...),
			FieldConstraint{Field: "payload", Kind: ConstraintPattern, Value: `\S`},
		),
	})
}

func registerToolValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.RecordedToolInvocation](),
		Constraints: []FieldConstraint{{Field: "name", Kind: ConstraintPattern, Value: `\S`}},
	})
	nonEmpty[protocol.InspectToolRequest](s, "workspaceId")
	s.union(UnionSpec{Discriminator: "origin", GoType: typeOf[protocol.ToolID](), Variants: []VariantSpec{
		{Tag: string(protocol.ToolBuiltin), Required: []string{"name", "version", "fingerprint"}, AllowedValues: []AllowedValueSet{{Field: "name", Values: builtInNames()}}},
		{Tag: string(protocol.ToolPlugin), Required: []string{"name", "version", "fingerprint", "source"}},
		{Tag: string(protocol.ToolMCP), Required: []string{"name", "version", "fingerprint", "serverId"}},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ToolID](), Constraints: []FieldConstraint{
		{Field: "name", Kind: ConstraintNonEmpty}, {Field: "version", Kind: ConstraintNonEmpty}, {Field: "serverId", Kind: ConstraintNonEmpty}, {Field: "fingerprint", Kind: ConstraintPattern, Value: framevalue.DigestPattern()},
	}})
}

func registerItemValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ItemFields](),
		Constraints: slices.Concat(requiredResourceIdentity("id"), requiredResourceIdentity("runId"), []FieldConstraint{
			{Field: "durationMillis", Kind: ConstraintNonNegative},
			{Field: "durationMillis", Kind: ConstraintMaximum, Limit: duration.MaxMilliseconds},
			{Field: "droppedMessages", Kind: ConstraintNonNegative},
		}),
	})
}
