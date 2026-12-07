package dispatch

import (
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
	liveStatuses := allowedItemStatuses(protocol.ItemStatusRunning, protocol.ItemStatusCompleted, protocol.ItemStatusIncomplete)
	terminalStatuses := allowedItemStatuses(protocol.ItemStatusCompleted, protocol.ItemStatusIncomplete)
	live := []VariantSpec{
		{
			Tag: string(protocol.ItemTypeUserMessage), Required: slices.Concat(createdItemFields, []string{"inputOrigin", "input"}),
			AllowedValues: allowedItemStatuses(protocol.ItemStatusCompleted),
		}, {
			Tag: string(protocol.ItemTypeAgentMessage), Required: createdItemFields, Optional: messagePayload,
			AllowedValues: liveStatuses,
		}, {
			Tag: string(protocol.ItemTypeReasoning), Required: createdItemFields, Optional: slices.Concat(reasoningText, []string{"redacted"}),
			AllowedValues: liveStatuses,
		}, {
			Tag: string(protocol.ItemTypeQuestion), Required: slices.Concat(createdItemFields, []string{"question"}),
			AllowedValues: allowedItemStatuses(protocol.ItemStatusCompleted),
		}, {
			Tag: string(protocol.ItemTypeToolCall), Required: slices.Concat(toolItemFields, []string{"tool"}), Optional: []string{"finishedAt", "durationMillis", "safetyClass", "approvalDecision", "error"},
			AllowedValues: liveStatuses,
		}, {
			Tag: string(protocol.ItemTypeCompaction), Required: slices.Concat(createdItemFields, []string{"summary"}), Optional: []string{"droppedMessages"},
			AllowedValues: allowedItemStatuses(protocol.ItemStatusCompleted),
		},
	}
	archive := slices.Clone(live)
	for index := range archive {
		variant := &archive[index]
		switch protocol.ItemType(variant.Tag) {
		case protocol.ItemTypeAgentMessage:
			variant.Required, variant.Optional = slices.Concat(variant.Required, messagePayload), nil
			variant.AllowedValues = terminalStatuses
		case protocol.ItemTypeReasoning:
			variant.Required, variant.Optional = slices.Concat(variant.Required, reasoningText), []string{"redacted"}
			variant.AllowedValues = terminalStatuses
		case protocol.ItemTypeToolCall:
			variant.AllowedValues = slices.Concat(terminalStatuses, allowedArtifactProblemTypes(
				protocol.ArtifactProblemInternalError, protocol.ArtifactProblemDeniedByUser, protocol.ArtifactProblemToolFailed,
				protocol.ArtifactProblemChildRunCanceled, protocol.ArtifactProblemToolCanceled,
			))
		}
	}
	s.union(UnionSpec{GoType: typeOf[protocol.Item](), Variants: live})
	s.union(UnionSpec{GoType: typeOf[protocol.ArtifactItem](), Variants: archive})
}

func registerItemUnions(s *Shapes) {
	registerTranscriptItemUnions(s)
	s.union(UnionSpec{
		GoType: typeOf[protocol.ItemDelta](),
		Variants: []VariantSpec{
			{Tag: string(protocol.DeltaContent), Required: []string{"text"}},
			{Tag: string(protocol.DeltaReasoning), Required: []string{"text"}},
			{Tag: string(protocol.DeltaToolArguments), Required: []string{"argumentsTextDelta"}},
			{Tag: string(protocol.DeltaToolOutput), Required: []string{"text"}},
		},
	})

	s.union(UnionSpec{
		GoType: typeOf[protocol.CapabilityRequirement](),
		Variants: []VariantSpec{
			{Tag: string(protocol.RequirementFeature), Required: []string{"name"}},
			{Tag: string(protocol.RequirementInterruptType), Required: []string{"name"}},
			{Tag: string(protocol.RequirementRuntimeTopic), Required: []string{"name"}},
		},
	})

	s.union(UnionSpec{
		GoType: typeOf[protocol.ItemListScope](),
		Variants: []VariantSpec{
			{Tag: string(protocol.ItemScopeSession), Required: []string{"sessionId"}},
			{Tag: string(protocol.ItemScopeRun), Required: []string{"runId"}, Optional: []string{"includeDescendants"}},
			{Tag: string(protocol.ItemScopeToolResults), Required: []string{"tool"}, Optional: []string{"includeDescendants"}},
		},
	})

	registerContentBlocks(s, typeOf[protocol.InputBlock]())
	registerContentBlocks(s, typeOf[protocol.ContentBlock](), "citations")

	s.union(UnionSpec{
		GoType: typeOf[protocol.QuestionField](),
		Variants: []VariantSpec{
			{Tag: string(protocol.QuestionFieldText), Required: []string{"prompt"}, Optional: []string{"header"}},
			{Tag: string(protocol.QuestionFieldChoice), Required: []string{"prompt", "options"}, Optional: []string{"header", "multiple", "allowCustom"}},
		},
	})
}

func registerContentBlocks(s *Shapes, typ reflect.Type, textOptional ...string) {
	s.union(UnionSpec{
		GoType: typ,
		Variants: []VariantSpec{
			{Tag: string(protocol.ContentBlockText), Required: []string{"text"}, Optional: textOptional},
			{Tag: string(protocol.ContentBlockImage), Required: []string{"mime", "data"}},
			{Tag: string(protocol.ContentBlockReference), Required: []string{"label", "text"}},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typ,
		Constraints: []FieldConstraint{
			{Field: "text", Kind: ConstraintPattern, Value: `\S`},
			{Field: "mime", Kind: ConstraintPattern, Value: `^image/`},
		},
	})
}

func registerItemConditions(s *Shapes) {
	byteLimit := FieldConstraint{Field: "itemByteLimit", Kind: ConstraintPositive}
	for _, request := range []reflect.Type{typeOf[protocol.ItemReadWindow](), typeOf[protocol.ListItemsRequest]()} {
		s.valueConstraint(FieldConstraintSpec{GoType: request, Constraints: []FieldConstraint{byteLimit}})
	}
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.GetSessionSnapshotRequest](),
		Constraints: append(requiredResourceIdentity("sessionId"), byteLimit),
	})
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

	runtimeItemRules := slices.Concat(terminalToolRules, []ConditionalRule{{
		When: []delivery.FieldCondition{
			{Field: "type", Operator: delivery.OperatorEquals, Value: string(protocol.ItemTypeToolCall)},
			{Field: "status", Operator: delivery.OperatorEquals, Value: string(protocol.ItemStatusRunning)},
		},
		Forbidden: []string{"finishedAt", "durationMillis"},
	}, {
		When: []delivery.FieldCondition{
			{Field: "type", Operator: delivery.OperatorEquals, Value: string(protocol.ItemTypeAgentMessage)},
			{Field: "status", Operator: delivery.OperatorEquals, Value: string(protocol.ItemStatusRunning)},
		},
		Forbidden: []string{"phase"},
	}, {
		When: []delivery.FieldCondition{
			{Field: "type", Operator: delivery.OperatorEquals, Value: string(protocol.ItemTypeAgentMessage)},
			{Field: "status", Operator: delivery.OperatorEquals, Value: string(protocol.ItemStatusCompleted)},
		},
		Required: []string{"phase", "content"},
	}, {
		When: []delivery.FieldCondition{
			{Field: "type", Operator: delivery.OperatorEquals, Value: string(protocol.ItemTypeReasoning)},
			{Field: "status", Operator: delivery.OperatorEquals, Value: string(protocol.ItemStatusCompleted)},
		},
		Required: []string{"text"},
	}})
	for _, visible := range []struct {
		kind   protocol.ItemType
		fields []string
	}{
		{protocol.ItemTypeAgentMessage, []string{"phase", "content"}},
		{protocol.ItemTypeReasoning, []string{"text"}},
	} {
		runtimeItemRules = append(runtimeItemRules, ConditionalRule{
			When: []delivery.FieldCondition{
				{Field: "type", Operator: delivery.OperatorEquals, Value: string(visible.kind)},
				{Field: "status", Operator: delivery.OperatorEquals, Value: string(protocol.ItemStatusIncomplete)},
			}, Required: visible.fields,
		})
	}
	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.Item](),
		Rules:  runtimeItemRules,
	})
}

func builtInNames() []string {
	names := make([]string, 0, len(builtincontract.Names()))
	for _, name := range builtincontract.Names() {
		names = append(names, string(name))
	}
	return names
}

func registerToolRefUnion(s *Shapes) {
	s.union(UnionSpec{GoType: typeOf[protocol.ToolRef](), Variants: []VariantSpec{
		{Tag: string(protocol.ToolRefBuiltIn), Required: []string{"name"}, AllowedValues: []AllowedValueSet{{Field: "name", Values: builtInNames()}}},
		{Tag: string(protocol.ToolRefMCP), Required: []string{"server", "name"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.SetApprovalRuleRequest](), Rules: []ConditionalRule{
		{When: whenEquals("scope", "global"), Forbidden: []string{"sessionId"}},
		{When: whenEquals("scope", "session"), Required: []string{"sessionId"}},
		{When: whenEquals("scope", "workspace"), Required: []string{"sessionId"}},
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
	nonEmpty[protocol.InvokeToolRequest](s, "name")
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
