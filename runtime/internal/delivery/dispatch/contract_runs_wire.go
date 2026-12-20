package dispatch

import (
	"github.com/Tangerg/flame/sdk/go/duration"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"

	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func registerRunUnions(s *Shapes) {
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.StartTarget](), Variants: []VariantSpec{
		{Tag: string(protocol.StartExisting), Required: []string{"sessionId", "historyId", "condition"}},
		{Tag: string(protocol.StartNew), Required: []string{"opening"}},
	}})

	s.union(UnionSpec{Discriminator: "state",
		GoType: typeOf[protocol.Cancellation](),
		Variants: []VariantSpec{
			{Tag: string(protocol.CancellationRequested), Required: []string{"runId"}},
			{Tag: string(protocol.CancellationAlreadyStopping), Required: []string{"runId"}},
			{Tag: string(protocol.CancellationAlreadyEnded), Required: []string{"runId", "outcome"}},
		},
	})

	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.Outcome](), Variants: []VariantSpec{
		{Tag: string(runoutcome.Completed), Required: []string{"unresolved"}},
		{Tag: string(runoutcome.TimedOut), Required: []string{"unresolved", "problem"}},
		{Tag: string(runoutcome.Failed), Required: []string{"unresolved", "problem"}},
		{Tag: string(runoutcome.Canceled), Required: []string{"unresolved"}, Optional: []string{"detail"}},
		{Tag: string(runoutcome.Lost), Required: []string{"unresolved", "lossReason"}, Optional: []string{"detail"}},
	}})
}

func registerEventUnions(s *Shapes) {

	runtimeEvents := []VariantSpec{
		{Tag: string(protocol.RuntimeFilesChanged), Required: []string{"sequence", "paths"}, Optional: []string{"watchId", "workspace"}},
		{Tag: string(protocol.RuntimeSkillsChanged), Required: []string{"sequence"}, Optional: []string{"names"}},
		{Tag: string(protocol.RuntimePluginsChanged), Required: []string{"sequence"}},
		{Tag: string(protocol.RuntimeMCPChanged), Required: []string{"sequence"}, Optional: []string{"servers"}},
		{Tag: string(protocol.RuntimePluginDataChanged), Required: []string{"sequence"}},
		{Tag: string(protocol.RuntimeSessionsChanged), Required: []string{"sequence"}, Optional: []string{"sessionIds"}},
		{Tag: string(protocol.RuntimeShellsChanged), Required: []string{"sequence", "sessionIds"}},
		{Tag: string(protocol.RuntimeRunsChanged), Required: []string{"sequence"}, Optional: []string{"runIds", "sessionIds"}},
		{Tag: string(protocol.RuntimePlanChanged), Required: []string{"sequence"}, Optional: []string{"sessionIds"}},
		{Tag: string(protocol.RuntimeGoalsChanged), Required: []string{"sequence"}, Optional: []string{"sessionIds"}},
		{Tag: string(protocol.RuntimeInterruptsChanged), Required: []string{"sequence"}, Optional: []string{"runIds", "sessionIds"}},
		{Tag: string(protocol.RuntimeHooksChanged), Required: []string{"sequence"}},
		{Tag: string(protocol.RuntimeModelsChanged), Required: []string{"sequence"}},
		{Tag: string(protocol.RuntimeApprovalsChanged), Required: []string{"sequence"}},
		{Tag: string(protocol.RuntimeProjectsChanged), Required: []string{"sequence"}},
		{Tag: string(protocol.RuntimeTaskWorktreesChanged), Required: []string{"sequence"}},

		{Tag: string(protocol.RuntimeResync), Required: []string{"sequence", "topics"}, Optional: []string{"watchIds"}},
	}
	// Clients reject an event without a variant and drop the whole stream, so a
	// topic cannot ship without one.
	for _, topic := range protocol.RuntimeTopics() {
		if !slices.ContainsFunc(runtimeEvents, func(variant VariantSpec) bool { return variant.Tag == string(topic) }) {
			panic("dispatch: runtime topic " + string(topic) + " has no event variant")
		}
	}
	s.union(UnionSpec{Discriminator: "type", GoType: typeOf[protocol.RuntimeEvent](), Variants: runtimeEvents})
}

func registerRunConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.RunSummary](),
		Rules: append([]ConditionalRule{{
			Required: []string{"provider", "model", "createdAt"},
		}, {
			When:     whenEquals("status", string(protocol.RunStatusFinished)),
			Required: []string{"outcome", "finishedAt"},
		}, {
			When:      whenEquals("status", string(protocol.RunStatusRunning)),
			Forbidden: []string{"outcome", "finishedAt"},
		}, {
			When:      whenEquals("status", string(protocol.RunStatusWaiting)),
			Forbidden: []string{"outcome", "finishedAt"},
		}}, childLineageRules()...),
	})

	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.RunRef](),
		Rules: []ConditionalRule{{
			When:     whenEquals("status", string(protocol.RunStatusRunning)),
			Required: []string{"activeSegmentId"},
		}, {
			When:      whenEquals("status", string(protocol.RunStatusWaiting)),
			Forbidden: []string{"activeSegmentId"},
		}, {
			When:      whenEquals("status", string(protocol.RunStatusFinished)),
			Forbidden: []string{"activeSegmentId"},
		}, {
			When:      whenPresent("spawnedByItemId"),
			Forbidden: []string{"capabilities", "maxModelCalls"},
		}},
	})

}

func childLineageRules() []ConditionalRule {
	edges := []string{"spawnedByItemId", "parentRunId", "rootRunId"}
	rules := make([]ConditionalRule, 0, len(edges))
	for index, edge := range edges {
		others := append(append([]string{}, edges[:index]...), edges[index+1:]...)
		rules = append(rules, ConditionalRule{
			When:     whenPresent(edge),
			Required: others,
		})
	}
	return rules
}

func registerRunValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.StartTarget](), Constraints: slices.Concat(
		requiredResourceIdentity("sessionId"), requiredResourceIdentity("historyId"), []FieldConstraint{{Field: "condition", Kind: ConstraintNonEmpty}},
	)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Started](), Constraints: slices.Concat(
		requiredResourceIdentity("sessionId"), requiredResourceIdentity("historyId"), requiredResourceIdentity("runId"), requiredResourceIdentity("userItemId"),
	)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.StartRunRequest](), Constraints: []FieldConstraint{{Field: "input", Kind: ConstraintNonEmptyItems}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Restrictions](), Constraints: []FieldConstraint{{Field: "maxModelCalls", Kind: ConstraintPositive}}})

	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.RunSummary](),
		Constraints: append(append(append(append(append(append(requiredResourceIdentity("id"),
			requiredResourceIdentity("sessionId")...), resourceIdentity("spawnedByItemId")...),
			resourceIdentity("parentRunId")...), resourceIdentity("rootRunId")...),
			[]FieldConstraint{
				{Field: "provider", Kind: ConstraintNonEmpty},
				{Field: "model", Kind: ConstraintNonEmpty},
			}...),
			modelSelectionIdentities()...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.RunRef](),
		Constraints: append(resourceIdentity("activeSegmentId"),
			FieldConstraint{Field: "contextTokens", Kind: ConstraintNonNegative},
			FieldConstraint{Field: "maxModelCalls", Kind: ConstraintPositive}),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.RunMetrics](),
		Constraints: []FieldConstraint{
			{Field: "steps", Kind: ConstraintNonNegative},
			{Field: "activeDurationMillis", Kind: ConstraintNonNegative},
			{Field: "activeDurationMillis", Kind: ConstraintMaximum, Limit: duration.MaxMilliseconds},
		},
	})
	nonNegative[protocol.ModelUsage](s,
		"inputTokens", "outputTokens", "cacheReadTokens", "cacheWriteTokens", "reasoningTokens", "costUsd",
	)
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.Usage](),
		Constraints: modelUsageMapIdentities("byModel"),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.RunCapabilities](),
		Constraints: []FieldConstraint{
			{Field: "requiredFeatures", Kind: ConstraintUniqueItems},
			{Field: "interruptTypes", Kind: ConstraintUniqueItems},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.GenerationParams](),
		Constraints: []FieldConstraint{
			{Field: "temperature", Kind: ConstraintNonNegative},
			{Field: "temperature", Kind: ConstraintMaximum, Limit: 2},
			{Field: "maxOutputTokens", Kind: ConstraintPositive},
			{Field: "topP", Kind: ConstraintNonNegative},
			{Field: "topP", Kind: ConstraintMaximum, Limit: 1},
			{Field: "stop", Kind: ConstraintNonEmptyItems},
			{Field: "stop", Kind: ConstraintUniqueItems},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ModelTokenLimits](),
		Constraints: []FieldConstraint{
			{Field: "contextWindow", Kind: ConstraintPositive},
			{Field: "maxInputTokens", Kind: ConstraintPositive},
			{Field: "maxOutputTokens", Kind: ConstraintPositive},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.Question](),
		Constraints: []FieldConstraint{
			{Field: "fields", Kind: ConstraintNonEmptyItems},
			{Field: "fields", Kind: ConstraintMaxItems, Limit: questioncontract.MaximumFields},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.QuestionField](),
		Constraints: []FieldConstraint{
			{Field: "prompt", Kind: ConstraintPattern, Value: `\S`},
			{Field: "header", Kind: ConstraintMaxLength, Limit: transcript.MaximumQuestionHeaderCharacters},
			{Field: "options", Kind: ConstraintMinItems, Limit: questioncontract.MinimumOptions},
			{Field: "options", Kind: ConstraintMaxItems, Limit: questioncontract.MaximumOptions},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.QuestionOption](),
		Constraints: []FieldConstraint{
			{Field: "label", Kind: ConstraintPattern, Value: `\S`},
		},
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GetRunRequest](), Constraints: append(append(requiredResourceIdentity("runId"), requiredResourceIdentity("sessionId")...), requiredResourceIdentity("historyId")...)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.RunOptions](), Constraints: []FieldConstraint{{Field: "maxModelCalls", Kind: ConstraintPositive}}})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.PluginCommandRequest](),
		Constraints: []FieldConstraint{
			{Field: "namespace", Kind: ConstraintNonEmpty},
			{Field: "namespace", Kind: ConstraintPattern, Value: operation.ReplayNamespacePattern()},
			{Field: "key", Kind: ConstraintPattern, Value: protocol.IdempotencyKeyPattern},
			{Field: "key", Kind: ConstraintMaxLength, Limit: protocol.MaximumIdempotencyKeyCharacters},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.CancelRunRequest](),
		Constraints: append(append(append(requiredResourceIdentity("runId"), requiredResourceIdentity("sessionId")...), requiredResourceIdentity("historyId")...), []FieldConstraint{
			{Field: "condition", Kind: ConstraintNonEmpty},
			{Field: "reason", Kind: ConstraintMaxLength, Limit: runs.MaxCancellationReasonCharacters},
		}...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.SteerRunRequest](),
		Constraints: append(requiredResourceIdentity("rootRunId"), []FieldConstraint{
			{Field: "condition", Kind: ConstraintNonEmpty},
			{Field: "input", Kind: ConstraintNonEmptyItems},
		}...),
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Delivery](), Constraints: append(requiredResourceIdentity("userItemId"), requiredResourceIdentity("rootRunId")...)})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ListRunsRequest](),
		Constraints: append(append(append(append(resourceIdentity("sessionId"), resourceIdentity("historyId")...), resourceIdentity("rootRunId")...), resourceIdentity("parentRunId")...), []FieldConstraint{
			{Field: "status", Kind: ConstraintNonEmptyItems},
			{Field: "status", Kind: ConstraintUniqueItems},
		}...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.ListRequestsRequest](),
		Constraints: append(resourceIdentity("sessionId"), resourceIdentity("rootRunId")...),
	})
}
