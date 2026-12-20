package dispatch

import (
	"regexp"

	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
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
func registerTrajectoryObservationConstraints(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Invocation](), Rules: []ConditionalRule{
		{When: whenEquals("state", string(protocol.ModelInvocationStarted)), Forbidden: []string{"endedAt", "usage", "firstOutputMs", "observedText", "problem"}},
		{When: whenEquals("state", string(protocol.ModelInvocationCompleted)), Required: []string{"endedAt"}},
		{When: whenEquals("state", string(protocol.ModelInvocationFailed)), Required: []string{"endedAt"}},
		{When: whenEquals("state", string(protocol.ModelInvocationUnknown)), Required: []string{"endedAt"}, Forbidden: []string{"firstOutputMs"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Attempt](), Rules: []ConditionalRule{
		{When: whenEquals("state", string(protocol.AttemptReserved)), Forbidden: []string{"endedAt", "sentAt", "usage", "response", "problem", "pricing"}},
		{When: whenEquals("state", string(protocol.AttemptSent)), Required: []string{"sentAt"}, Forbidden: []string{"endedAt"}},
		{When: whenEquals("state", string(protocol.AttemptSucceeded)), Required: []string{"endedAt"}},
		{When: whenEquals("state", string(protocol.AttemptFailed)), Required: []string{"endedAt"}},
		{When: whenEquals("state", string(protocol.AttemptUnknown)), Required: []string{"endedAt"}},
		{When: whenEquals("state", string(protocol.AttemptNotSent)), Required: []string{"endedAt"}, Forbidden: []string{"sentAt", "usage", "response", "pricing"}},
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
func registerTrajectoryValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListInvocationsRequest](), Constraints: requiredResourceIdentity("runId")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListAttemptsRequest](), Constraints: []FieldConstraint{
		{Field: "callId", Kind: ConstraintNonEmpty}, {Field: "callId", Kind: ConstraintIdentity}, {Field: "callId", Kind: ConstraintMaxLength, Limit: modelref.MaximumInvocationIDCharacters},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Attempt](), Constraints: []FieldConstraint{
		{Field: "index", Kind: ConstraintPositive}, {Field: "firstOutputMs", Kind: ConstraintNonNegative}, {Field: "callId", Kind: ConstraintNonEmpty}, {Field: "id", Kind: ConstraintNonEmpty},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Invocation](), Constraints: append(requiredResourceIdentity("runId"), FieldConstraint{Field: "firstOutputMs", Kind: ConstraintNonNegative}, FieldConstraint{Field: "id", Kind: ConstraintNonEmpty})})
}
