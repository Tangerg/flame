package delivery

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	SessionsList               Name = "sessions.list"
	SessionsGet                Name = "sessions.get"
	sessionsSnapshot           Name = "sessions.snapshot"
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
	registry.command(MethodMeta{
		Name: SessionsSetDefaults, GoName: "SetSessionDefaults", Result: reflect.TypeFor[*protocol.SessionDefaults](),
		Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrModelUnavailable},
	}, atomicReplay((*Handler).commitSessionDefaults))
	registry.command(MethodMeta{
		Name: SessionsSetFavorite, GoName: "SetFavorite", Result: reflect.TypeFor[*protocol.Preferences](),
		Errors: []protocol.ProblemKind{protocol.ErrNotFound},
	}, atomicReplay((*Handler).commitFavorite))
	registry.query(MethodMeta{Name: SessionsList, GoName: "ListSessions"},
		(*Handler).ListSessions)

	registry.query(MethodMeta{
		Name: SessionsGet, GoName: "GetSession",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound},
	}, (*Handler).GetSession)

	registry.query(MethodMeta{
		Name: sessionsSnapshot, GoName: "GetSessionSnapshot",
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound},
		Materializes:    []Name{ItemsList, RunsList, RequestsList, planGet, goalsGet},
		CapabilityRules: descendantsRequireChildRuns("includeChildren"),
	}, (*Handler).GetSessionSnapshot)

	registry.subscription(MethodMeta{
		Name: SessionsWatch, GoName: "WatchSession",
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrCursorExpired, protocol.ErrCursorInvalid},
		CapabilityRules: descendantsRequireChildRuns("includeChildren"),
	}, (*Handler).WatchSession)

	registry.command(MethodMeta{
		Name: SessionsCreate, GoName: "CreateSession",
		Errors: []protocol.ProblemKind{protocol.ErrWorkspaceUnavailable, protocol.ErrIsolationUnavailable, protocol.ErrBindingInvalid, protocol.ErrModelUnavailable}, Result: reflect.TypeFor[*protocol.SessionInfo](),
	}, atomicReplay((*Handler).commitCreateSession))

	registry.command(MethodMeta{
		Name: SessionsUpdate, GoName: "UpdateSession",
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrBindingLocked,
			protocol.ErrBindingInvalid, protocol.ErrIsolationUnavailable,
		},
		CapabilityRules: []CapabilityRule{
			{When: []FieldCondition{{Field: "workspaceId", Operator: OperatorPresent}}, Requires: []string{protocol.FeatureRelocate}},
		}, Result: reflect.TypeFor[*protocol.Session](),
	}, atomicReplay((*Handler).commitUpdateSession))

	registry.command(MethodMeta{
		Name: SessionsDelete, GoName: "DeleteSession",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrMaintenancePending, protocol.ErrSessionBusy, protocol.ErrEffectUnresolved}, Result: reflect.TypeFor[*protocol.Removed](),
	}, atomicReplay((*Handler).commitDeleteSession))

	registry.command(MethodMeta{
		Name: SessionsAcknowledgeEffects, GoName: "AcknowledgeEffects",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrMaintenancePending}, Result: reflect.TypeFor[*protocol.AcknowledgedEffects](),
	}, atomicReplay((*Handler).commitAcknowledgement))

	historyErrors := []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrVersionConflict,
		protocol.ErrSessionBusy, protocol.ErrBoundaryInvalid, protocol.ErrWorkspaceChanged,
		protocol.ErrEffectUnresolved,
	}
	registry.query(MethodMeta{Name: "history.preview", GoName: "PreviewHistory", Errors: historyErrors, CapabilityRules: []CapabilityRule{
		{When: []FieldCondition{{Field: "scope", Operator: OperatorEquals, Value: string(protocol.RollbackFiles)}}, Requires: []string{protocol.FeatureCheckpoints}},
		{When: []FieldCondition{{Field: "scope", Operator: OperatorEquals, Value: string(protocol.RollbackHistoryAndFiles)}}, Requires: []string{protocol.FeatureCheckpoints}},
		{When: []FieldCondition{{Field: "newTask", Operator: OperatorTrue}}, Requires: []string{protocol.FeatureGit}},
	}}, (*Handler).PreviewHistory)
	registry.query(MethodMeta{Name: "history.operation", GoName: "HistoryOperation", Errors: []protocol.ProblemKind{protocol.ErrNotFound}}, (*Handler).HistoryOperation)
	registry.external(MethodMeta{Name: sessionsFork, GoName: "ForkHistory", Result: reflect.TypeFor[*protocol.Forked](), Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrVersionConflict, protocol.ErrHistoryChanged,
		protocol.ErrSessionBusy,
		protocol.ErrBoundaryInvalid, protocol.ErrBindingInvalid, protocol.ErrWorkspaceChanged, protocol.ErrContentGone,
	}}, (*Handler).replayFork)
	registry.external(MethodMeta{Name: sessionsRollback, GoName: "RollbackHistory", Result: reflect.TypeFor[*protocol.RollbackResult](), Errors: historyErrors}, (*Handler).replayRollback)
	registry.command(MethodMeta{Name: historyExport, GoName: "ExportHistory", Result: reflect.TypeFor[*protocol.Exported](),
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrSessionBusy, protocol.ErrExportTooLarge, protocol.ErrRendererUnavailable, protocol.ErrArchiveInvalid, protocol.ErrContentGone},
		CapabilityRules: append(requires(protocol.FeatureSessionExport), descendantsRequireChildRuns("includeChildren")...),
	}, atomicReplay((*Handler).commitExport))

	registry.query(MethodMeta{Name: historyPreviewRestore, GoName: "PreviewRestore",
		Errors:          []protocol.ProblemKind{protocol.ErrArchiveInvalid, protocol.ErrArchiveRevision, protocol.ErrIdentityConflict, protocol.ErrWorkspaceUnavailable, protocol.ErrContentGone},
		CapabilityRules: requires(protocol.FeatureSessionExport),
	}, (*Handler).PreviewRestore)

	registry.command(MethodMeta{Name: historyRestore, GoName: "RestoreHistory", Result: reflect.TypeFor[*protocol.Restored](),
		Errors:          []protocol.ProblemKind{protocol.ErrArchiveInvalid, protocol.ErrArchiveRevision, protocol.ErrIdentityConflict, protocol.ErrSessionBusy, protocol.ErrContentGone, protocol.ErrEffectUnresolved},
		CapabilityRules: requires(protocol.FeatureSessionExport),
	}, atomicReplay((*Handler).commitRestore))
}
