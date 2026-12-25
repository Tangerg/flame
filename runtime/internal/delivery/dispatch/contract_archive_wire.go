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
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ArchiveRun](), Rules: []ConditionalRule{
		{When: whenPresent("parentRunId"), Required: []string{"spawnedByItemId"}, Forbidden: []string{"openingItemId", "messageMark"}},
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
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Archive](), Constraints: []FieldConstraint{
		{Field: "format", Kind: ConstraintPattern, Value: "^" + regexp.QuoteMeta(protocol.ArchiveFormat) + "$"},
		{Field: "revision", Kind: ConstraintPattern, Value: "^" + regexp.QuoteMeta(protocol.ArchiveRevision) + "$"},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Trajectory](), Constraints: []FieldConstraint{
		{Field: "revision", Kind: ConstraintPattern, Value: "^" + regexp.QuoteMeta(protocol.TrajectoryRevision) + "$"},
	}})
	nonEmpty[protocol.ArchiveSession](s, "id")
	nonEmpty[protocol.ArchiveItem](s, "id", "runId", "ordinal", "revision")
	nonEmpty[protocol.ArchiveRun](s, "id", "rootRunId")
	nonEmpty[protocol.ArchiveResult](s, "itemId")
	nonEmpty[protocol.ModelMessage](s, "index", "role", "rootRunId")
	nonEmpty[protocol.ArchiveBlob](s, "sha256", "bytes", "mediaType")
	nonEmpty[protocol.PreviewRestoreRequest](s, "ref", "sha256", "workspaceId")
	nonEmpty[protocol.ExportHistoryRequest](s, "sessionId", "historyId")
}

func registerModelCallValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GetModelCallRequest](), Constraints: append(
		[]FieldConstraint{{Field: "callId", Kind: ConstraintNonEmpty}}, boundedIdentity("callId", modelcall.MaximumIDCharacters)...)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ModelCall](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintNonEmpty}, {Field: "firstOutputMs", Kind: ConstraintNonNegative},
	}})
}
