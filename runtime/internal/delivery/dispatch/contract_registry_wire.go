package dispatch

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var shapes = buildShapes()

func buildShapes() *Shapes {
	s := &Shapes{}
	registerNotifications(s)
	registerShellConstraints(s)
	registerRunUnions(s)
	registerRequestUnions(s)
	registerTrajectoryObservationConstraints(s)
	registerItemUnions(s)
	registerProviderUnions(s)
	registerMCPUnions(s)
	registerPluginUnions(s)
	registerApprovalSubjectUnion(s)
	registerDiffUnions(s)
	registerObjectConstraints(s)
	registerCarriedShapes(s)
	registerValueConstraints(s)
	return s
}

func registerNotifications(s *Shapes) {
	s.notification(NotificationSpec{Name: NotificationStreamError, ParamsType: typeOf[protocol.StreamError]()})
	s.notification(NotificationSpec{Name: NotificationSessionPreview, ParamsType: typeOf[protocol.PreviewDelta]()})
	s.notification(NotificationSpec{Name: NotificationSessionPreviewEnd, ParamsType: typeOf[protocol.PreviewEnd]()})
	s.notification(NotificationSpec{Name: NotificationSessionChange, ParamsType: typeOf[protocol.ViewChange]()})
	s.notification(NotificationSpec{Name: NotificationSessionReset, ParamsType: typeOf[protocol.SessionReset]()})
	s.notification(NotificationSpec{Name: NotificationShellData, ParamsType: typeOf[protocol.ShellData]()})
	s.notification(NotificationSpec{Name: NotificationShellExit, ParamsType: typeOf[protocol.ShellExit]()})
	s.notification(NotificationSpec{Name: NotificationShellGap, ParamsType: typeOf[protocol.ShellGap]()})
	s.notification(NotificationSpec{Name: NotificationPluginChunk, ParamsType: typeOf[protocol.PluginChunk]()})
	s.notification(NotificationSpec{Name: NotificationPluginResult, ParamsType: typeOf[protocol.PluginReply]()})
	s.notification(NotificationSpec{Name: NotificationCatalogInvalidate, ParamsType: typeOf[protocol.Invalidation]()})
	s.notification(NotificationSpec{Name: NotificationCatalogResync, ParamsType: typeOf[protocol.CatalogResync]()})
}

func typeOf[T any]() reflect.Type { return reflect.TypeFor[T]() }

func registerObjectConstraints(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.CommandDecision](), Rules: []ConditionalRule{
		{When: whenEquals("state", string(protocol.DecisionDone)), Required: []string{"value"}, Forbidden: []string{"failure", "retryAfterMs"}},
		{When: whenEquals("state", string(protocol.DecisionFailed)), Required: []string{"failure"}, Forbidden: []string{"value", "retryAfterMs"}},
		{When: whenEquals("state", string(protocol.DecisionPending)), Forbidden: []string{"value", "failure"}},
		{When: whenEquals("state", string(protocol.DecisionRetired)), Forbidden: []string{"value", "failure", "retryAfterMs", "effects"}},
		{When: whenEquals("state", string(protocol.DecisionUnconfirmed)), RequiredAny: []string{"failure", "effects"}, Forbidden: []string{"value", "retryAfterMs"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.CommandLookup](), Rules: []ConditionalRule{
		{When: whenEquals("state", string(protocol.LookupAbsent)), Forbidden: []string{"receipt", "decision", "rejection", "body", "outcome", "retirement", "retryAfterMs"}},
		{When: whenEquals("state", string(protocol.LookupProcessing)), Forbidden: []string{"receipt", "decision", "rejection", "body", "outcome", "retirement"}},
		{When: whenEquals("state", string(protocol.LookupRejected)), Required: []string{"receipt", "rejection"}, Forbidden: []string{"decision", "body", "outcome", "retirement", "retryAfterMs"}},
		{When: whenEquals("state", string(protocol.LookupAccepted)), Required: []string{"receipt", "outcome", "body"}, Forbidden: []string{"rejection", "retirement"}},
		{When: whenEquals("state", string(protocol.LookupRetired)), Required: []string{"retirement", "body"}, Forbidden: []string{"rejection", "decision", "retryAfterMs"}},
		{When: whenEquals("state", string(protocol.LookupExpired)), Forbidden: []string{"decision", "rejection", "body", "outcome", "retirement", "retryAfterMs"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.FailureData](), Rules: []ConditionalRule{
		{When: whenEquals("recovery", string(protocol.RecoverWait)), Required: []string{"retryAfterMs"}},
	}})
	registerSessionConditions(s)
	registerHookConditions(s)
	registerPluginTerminalConditions(s)
	registerApprovalConditions(s)
	registerWorkspaceConditions(s)
	registerGoalConditions(s)
	registerItemConditions(s)
	registerMCPConditions(s)
	registerArchiveConditions(s)
}

func registerCarriedShapes(s *Shapes) {
	s.carriedShape(CarriedSpec{Carrier: "history.fork.remap", GoType: typeOf[[]protocol.IdentityMap]()})
	s.carriedShape(CarriedSpec{Carrier: protocol.ArchiveRevision, GoType: typeOf[protocol.Archive]()})
	s.carriedShape(CarriedSpec{Carrier: protocol.TrajectoryRevision, GoType: typeOf[protocol.Trajectory]()})
	s.carriedShape(CarriedSpec{Carrier: "params." + protocol.CommandMember, GoType: typeOf[protocol.CommandIn]()})
	s.carriedShape(CarriedSpec{Carrier: "error.data", GoType: typeOf[protocol.FailureData]()})
	s.carriedShape(CarriedSpec{Carrier: protocol.HTTPProblemMediaType, GoType: typeOf[protocol.HTTPProblem]()})
}

func registerValueConstraints(s *Shapes) {
	registerCollectionValues(s)
	registerSessionValues(s)
	registerProjectValues(s)
	registerArchiveValues(s)
	registerRunValues(s)
	registerTrajectoryValues(s)
	registerPlanValues(s)
	registerWorkspaceValues(s)
	registerUsageValues(s)
	registerFeedbackValues(s)
	registerSkillValues(s)
	registerHookValues(s)
	registerApprovalValues(s)
	registerMCPValues(s)
	registerPluginValues(s)
	registerProviderValues(s)
	registerModelValues(s)
	registerToolValues(s)
	registerAuthoringContextValues(s)
	registerGoalValues(s)
	registerRuntimeValues(s)
}

func registerCollectionValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.PageContinuation](),
		Constraints: []FieldConstraint{{
			Field: "next", Kind: ConstraintMaxLength, Limit: protocol.MaximumPaginationCursorCharacters,
		}},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.PageQuery](),
		Constraints: []FieldConstraint{
			{Field: "limit", Kind: ConstraintPositive},
			{Field: "limit", Kind: ConstraintMaximum, Limit: pagination.MaximumPageSize},
			{Field: "cursor", Kind: ConstraintMaxLength, Limit: protocol.MaximumPaginationCursorCharacters},
		},
	})
}

func nonEmpty[Request any](s *Shapes, fields ...string) {
	constraints := make([]FieldConstraint, 0, len(fields))
	for _, field := range fields {
		constraints = append(constraints, FieldConstraint{Field: field, Kind: ConstraintNonEmpty})
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[Request](), Constraints: constraints})
}

func nonNegative[Shape any](s *Shapes, fields ...string) {
	constraints := make([]FieldConstraint, 0, len(fields))
	for _, field := range fields {
		constraints = append(constraints, FieldConstraint{Field: field, Kind: ConstraintNonNegative})
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[Shape](), Constraints: constraints})
}

func boundedIdentity(field string, maximumCharacters int64) []FieldConstraint {
	return []FieldConstraint{
		{Field: field, Kind: ConstraintIdentity},
		{Field: field, Kind: ConstraintMaxLength, Limit: maximumCharacters},
	}
}

func requiredResourceIdentity(field string) []FieldConstraint {
	return append([]FieldConstraint{{Field: field, Kind: ConstraintNonEmpty}}, resourceIdentity(field)...)
}

func resourceIdentity(field string) []FieldConstraint {
	return boundedIdentity(field, protocol.MaximumResourceIdentityCharacters)
}

func registerShellConstraints(s *Shapes) {
	nonEmpty[protocol.ShellKey](s, "sessionId", "shellId")
	nonEmpty[protocol.ReleaseShellRequest](s, "version")
	nonEmpty[protocol.ListShellsRequest](s, "sessionId")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Shell](), Constraints: []FieldConstraint{
		{Field: "id", Kind: ConstraintNonEmpty}, {Field: "version", Kind: ConstraintNonEmpty}, {Field: "sessionId", Kind: ConstraintNonEmpty}, {Field: "runId", Kind: ConstraintNonEmpty}, {Field: "itemId", Kind: ConstraintNonEmpty}, wideField("first"), wideField("next"),
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ShellStart](), Constraints: []FieldConstraint{wideField("from")}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ShellData](), Constraints: []FieldConstraint{wideField("offset"), wideField("next"), {Field: "shellId", Kind: ConstraintNonEmpty}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ShellExit](), Constraints: []FieldConstraint{wideField("next"), {Field: "shellId", Kind: ConstraintNonEmpty}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ShellGap](), Constraints: []FieldConstraint{wideField("requested"), wideField("first"), wideField("next")}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.WatchShellRequest](), Constraints: []FieldConstraint{wideField("offset")}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ShellExit](), Rules: []ConditionalRule{
		{AllowedValues: []AllowedValueSet{{Field: "state", Values: []string{string(protocol.ShellExited), string(protocol.ShellLost)}}}},
		{When: whenEquals("state", string(protocol.ShellLost)), Forbidden: []string{"exitCode", "signal"}},
		{When: whenPresent("exitCode"), Forbidden: []string{"signal"}},
	}})
}
