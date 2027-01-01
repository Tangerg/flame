package dispatch

import (
	"regexp"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerArchiveConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.PreviewRestoreRequest](), Rules: []ConditionalRule{
		{When: whenEquals("mode", string(protocol.RestoreCreate)), Forbidden: []string{"existing"}},
		{When: whenEquals("mode", string(protocol.RestoreReplace)), Required: []string{"existing"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ArchiveItem](), Rules: []ConditionalRule{
		{When: whenEquals("kind", string(protocol.ItemUser)), Required: []string{"body.delivery"}},
		{When: whenEquals("kind", string(protocol.ItemTool)), Required: []string{"invocation"}, Forbidden: []string{"body.result", "body.structured", "body.resultRef"}},
		{When: whenPresent("invocation"), AllowedValues: []AllowedValueSet{{Field: "kind", Values: []string{string(protocol.ItemTool)}}}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ArchiveRun](), Rules: []ConditionalRule{
		{When: whenPresent("parentRunId"), Required: []string{"spawnedByItemId"}, Forbidden: []string{"messages"}},
		{When: whenPresent("spawnedByItemId"), Required: []string{"parentRunId"}},
	}})
}

func registerModelCallConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ModelCall](), Rules: []ConditionalRule{
		{When: whenEquals("state", string(protocol.ModelCallStarted)), Forbidden: []string{"endedAt", "served", "firstOutputMs", "tokens", "cost", "failure", "response"}},
		{When: whenEquals("state", string(protocol.ModelCallCompleted)), Required: []string{"endedAt"}, Forbidden: []string{"failure"}},
		{When: whenEquals("state", string(protocol.ModelCallFailed)), Required: []string{"endedAt"}},
		{When: whenEquals("state", string(protocol.ModelCallUnknown)), Required: []string{"endedAt"}, Forbidden: []string{"served", "tokens", "cost", "response"}},
		{When: whenPresent("cost"), Required: []string{"tokens"}},
	}})
}

func registerArchiveValues(s *Shapes) {
	exportedDocument[protocol.Archive](s, protocol.ArchiveFormat)
	exportedDocument[protocol.Trajectory](s, protocol.TrajectoryFormat)
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ArchiveSession](), Constraints: resourceIDs("id", "inheritedThrough")})
	nonEmpty[protocol.ArchiveItem](s, "id", "runId")
	nonEmpty[protocol.ArchiveRun](s, "id", "rootRunId")
	nonEmpty[protocol.ArchiveInvocation](s, "name")
	nonEmpty[protocol.ArchiveOffload](s, "id", "sha256")
	nonEmpty[protocol.ArchiveBlob](s, "sha256", "bytes", "mediaType")
	nonEmpty[protocol.PreviewRestoreRequest](s, "ref", "sha256", "workspaceId")
}

func exportedDocument[T any](s *Shapes, format string) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[T](), Constraints: []FieldConstraint{
		{Field: "format", Kind: ConstraintPattern, Value: "^" + regexp.QuoteMeta(format) + "$"},
		{Field: "revision", Kind: ConstraintNonEmpty},
	}})
}

func registerModelCallValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GetModelCallRequest](), Constraints: append(
		[]FieldConstraint{{Field: "callId", Kind: ConstraintNonEmpty}}, boundedIdentity("callId", modelcall.MaximumIDCharacters)...)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ModelCall](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintNonEmpty}, {Field: "firstOutputMs", Kind: ConstraintNonNegative},
	}})
}
