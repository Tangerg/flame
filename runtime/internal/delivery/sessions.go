package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	SessionsList               Name = "sessions.list"
	SessionsGet                Name = "sessions.get"
	sessionsSnapshot           Name = "sessions.snapshot"
	SessionsContext            Name = "sessions.context"
	SessionsWatch              Name = "sessions.watch"
	SessionsCreate             Name = "sessions.create"
	SessionsSetFavorite        Name = "sessions.setFavorite"
	SessionsSetDefaults        Name = "sessions.setDefaults"
	SessionsUpdate             Name = "sessions.update"
	SessionsDelete             Name = "sessions.delete"
	SessionsAcknowledgeEffects Name = "sessions.acknowledgeEffects"
	sessionsFork               Name = "history.fork"
	sessionsRollback           Name = "history.rollback"
	historyExport              Name = "history.export"
	historyPreviewRestore      Name = "history.previewRestore"
	historyRestore             Name = "history.restore"
)

func registerSessions(registry *Registry) {
	registerSessionShells(registry)
	registerSessionTrajectory(registry)
	registry.command[*protocol.SessionDefaults](MethodMeta{
		Name: SessionsSetDefaults, GoName: "SetSessionDefaults",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrModelUnavailable},
	}, atomicReplay((*handler).commitSessionDefaults))
	registry.command[*protocol.Preferences](MethodMeta{
		Name: SessionsSetFavorite, GoName: "SetFavorite",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound},
	}, atomicReplay((*handler).commitFavorite))
	registry.query(MethodMeta{Name: SessionsList, GoName: "ListSessions"},
		(*handler).ListSessions)

	registry.query(MethodMeta{
		Name: SessionsGet, GoName: "GetSession",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound},
	}, (*handler).GetSession)

	registry.query(MethodMeta{
		Name: sessionsSnapshot, GoName: "GetSessionSnapshot",
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound},
		Materializes:    []Name{ItemsList, RunsList, RequestsList, goalsGet},
		CapabilityRules: descendantsRequireChildRuns("includeChildren"),
	}, (*handler).GetSessionSnapshot)

	registry.query(MethodMeta{
		Name: SessionsContext, GoName: "GetSessionContext",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound},
	}, (*handler).GetSessionContext)

	registry.subscription(MethodMeta{
		Name: SessionsWatch, GoName: "WatchSession",
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound},
		CapabilityRules: descendantsRequireChildRuns("includeChildren"),
	}, (*handler).WatchSession)

	registry.command[*protocol.SessionInfo](MethodMeta{
		Name: SessionsCreate, GoName: "CreateSession",
		Errors: []protocol.ProblemKind{protocol.ErrWorkspaceUnavailable, protocol.ErrIsolationUnavailable, protocol.ErrBindingInvalid, protocol.ErrModelUnavailable},
	}, atomicReplay((*handler).commitCreateSession))

	registry.command[*protocol.Session](MethodMeta{
		Name: SessionsUpdate, GoName: "UpdateSession",
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrBindingLocked,
			protocol.ErrBindingInvalid, protocol.ErrIsolationUnavailable,
		},
		CapabilityRules: []CapabilityRule{
			{When: []FieldCondition{{Field: "workspaceId", Operator: OperatorPresent}}, Requires: []string{protocol.FeatureRelocate}},
		},
	}, atomicReplay((*handler).commitUpdateSession))

	registry.command[*protocol.Removed](MethodMeta{
		Name: SessionsDelete, GoName: "DeleteSession",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrMaintenancePending, protocol.ErrSessionBusy, protocol.ErrEffectUnresolved},
	}, atomicReplay((*handler).commitDeleteSession))

	registry.command[*protocol.AcknowledgedEffects](MethodMeta{
		Name: SessionsAcknowledgeEffects, GoName: "AcknowledgeEffects",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrMaintenancePending},
	}, atomicReplay((*handler).commitAcknowledgement))

	historyErrors := []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrVersionConflict,
		protocol.ErrSessionBusy, protocol.ErrBoundaryInvalid, protocol.ErrWorkspaceChanged,
		protocol.ErrEffectUnresolved,
	}
	registry.query(MethodMeta{Name: "history.preview", GoName: "PreviewHistory", Errors: historyErrors, CapabilityRules: []CapabilityRule{
		{When: []FieldCondition{{Field: "scope", Operator: OperatorEquals, Value: string(protocol.RollbackFiles)}}, Requires: []string{protocol.FeatureCheckpoints}},
		{When: []FieldCondition{{Field: "scope", Operator: OperatorEquals, Value: string(protocol.RollbackHistoryAndFiles)}}, Requires: []string{protocol.FeatureCheckpoints}},
		{When: []FieldCondition{{Field: "newTask", Operator: OperatorTrue}}, Requires: []string{protocol.FeatureGit}},
	}}, (*handler).PreviewHistory)
	registry.query(MethodMeta{Name: "history.operation", GoName: "HistoryOperation", Errors: []protocol.ProblemKind{protocol.ErrNotFound}}, (*handler).HistoryOperation)
	registry.external[*protocol.Forked](MethodMeta{Name: sessionsFork, GoName: "ForkHistory", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrVersionConflict, protocol.ErrHistoryChanged,
		protocol.ErrSessionBusy,
		protocol.ErrBoundaryInvalid, protocol.ErrBindingInvalid, protocol.ErrWorkspaceChanged, protocol.ErrContentGone,
	}}, (*handler).replayFork)
	registry.external[*protocol.RollbackResult](MethodMeta{Name: sessionsRollback, GoName: "RollbackHistory", Errors: historyErrors}, (*handler).replayRollback)
	registry.command[*protocol.Exported](MethodMeta{Name: historyExport, GoName: "ExportHistory",
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrSessionBusy, protocol.ErrExportTooLarge, protocol.ErrRendererUnavailable, protocol.ErrArchiveInvalid, protocol.ErrContentGone},
		CapabilityRules: append(requires(protocol.FeatureSessionExport), descendantsRequireChildRuns("includeChildren")...),
	}, atomicReplay((*handler).commitExport))

	registry.query(MethodMeta{Name: historyPreviewRestore, GoName: "PreviewRestore",
		Errors:          []protocol.ProblemKind{protocol.ErrArchiveInvalid, protocol.ErrArchiveRevision, protocol.ErrIdentityConflict, protocol.ErrWorkspaceUnavailable, protocol.ErrContentGone},
		CapabilityRules: requires(protocol.FeatureSessionExport),
	}, (*handler).PreviewRestore)

	registry.command[*protocol.Restored](MethodMeta{Name: historyRestore, GoName: "RestoreHistory",
		Errors:          []protocol.ProblemKind{protocol.ErrArchiveInvalid, protocol.ErrArchiveRevision, protocol.ErrIdentityConflict, protocol.ErrSessionBusy, protocol.ErrContentGone, protocol.ErrEffectUnresolved},
		CapabilityRules: requires(protocol.FeatureSessionExport),
	}, atomicReplay((*handler).commitRestore))
}
