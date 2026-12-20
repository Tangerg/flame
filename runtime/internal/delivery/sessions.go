package delivery

import (
	"context"
	"iter"
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const restoreTypeField = "restoreType"

const (
	SessionsList        Name = "sessions.list"
	SessionsGet         Name = "sessions.get"
	sessionsSnapshot    Name = "sessions.snapshot"
	SessionsWatch       Name = "sessions.watch"
	SessionsCreate      Name = "sessions.create"
	SessionsSetFavorite Name = "sessions.setFavorite"
	SessionsSetDefaults Name = "sessions.setDefaults"
	SessionsUpdate      Name = "sessions.update"
	SessionsDelete      Name = "sessions.delete"
	sessionsFork        Name = "history.fork"
	sessionsRollback    Name = "history.rollback"
	sessionsExport      Name = "history.export"
	SessionsImport      Name = "history.restore"
)

func registerSessions(registry *Registry) {
	registerSessionShells(registry)
	registerSessionTrajectory(registry)
	registry.requiredReplayCommand(MethodMeta{
		Name: SessionsSetDefaults, GoName: "SetSessionDefaults", Result: reflect.TypeFor[*protocol.SessionDefaults](),
		Errors: pluginProviderErrors(protocol.ErrSessionNotFound.Error(), protocol.ErrRevisionConflict.Error(), protocol.ErrModelUnavailable.Error()),
	}, atomicReplay((*Handler).commitSessionDefaults))
	registry.requiredReplayCommand(MethodMeta{
		Name: SessionsSetFavorite, GoName: "SetFavorite", Result: reflect.TypeFor[*protocol.Preferences](),
		Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrRevisionConflict.Error()},
	}, atomicReplay((*Handler).commitFavorite))
	registerExportTrajectory(registry)
	registry.query(MethodMeta{Name: SessionsList, GoName: "ListSessions"},
		func(service interface {
			ListSessions(context.Context, protocol.ListSessionsRequest) (*protocol.Page[protocol.SessionCard], error)
		}, ctx context.Context, request protocol.ListSessionsRequest) (*protocol.Page[protocol.SessionCard], error) {
			return service.ListSessions(ctx, request)
		})

	registry.query(MethodMeta{
		Name: SessionsGet, GoName: "GetSession",
		Errors: []string{protocol.ErrSessionNotFound.Error()},
	}, func(service interface {
		GetSession(context.Context, string) (*protocol.SessionInfo, error)
	}, ctx context.Context, request protocol.GetSessionRequest) (*protocol.SessionInfo, error) {
		return service.GetSession(ctx, request.SessionID)
	})

	registry.query(MethodMeta{
		Name: sessionsSnapshot, GoName: "GetSessionSnapshot",
		Errors:          []string{protocol.ErrSessionNotFound.Error()},
		Materializes:    []Name{ItemsList, RunsList, RequestsList, planGet, goalsGet},
		CapabilityRules: descendantsRequireChildRuns("includeChildren"),
	}, func(service interface {
		GetSessionSnapshot(context.Context, protocol.GetSessionSnapshotRequest) (*protocol.SessionView, error)
	}, ctx context.Context, request protocol.GetSessionSnapshotRequest) (*protocol.SessionView, error) {
		return service.GetSessionSnapshot(ctx, request)
	})

	registry.subscription(MethodMeta{
		Name: SessionsWatch, GoName: "WatchSession",
		Errors:          []string{protocol.ErrSessionNotFound.Error(), protocol.ErrReplayUnavailable.Error(), protocol.ErrReplayCursorInvalid.Error()},
		CapabilityRules: descendantsRequireChildRuns("includeChildren"),
	}, (interface {
		WatchSession(context.Context, protocol.WatchSessionRequest) (*protocol.WatchStart, iter.Seq2[protocol.SessionEvent, error], error)
	}).WatchSession)

	registry.command(MethodMeta{
		Name: SessionsCreate, GoName: "CreateSession",
		Errors: pluginProviderErrors(protocol.ErrWorkspaceUnavailable.Error(), protocol.ErrBindingInvalid.Error(), protocol.ErrIsolationUnavailable.Error()),
	}, func(service interface {
		CreateSession(context.Context, protocol.CreateSessionRequest) (*protocol.SessionInfo, error)
	}, ctx context.Context, request protocol.CreateSessionRequest) (*protocol.SessionInfo, error) {
		return service.CreateSession(ctx, request)
	}).withOwnedReplay(atomicReplay((interface {
		commitCreateSession(context.Context, protocol.CreateSessionRequest, atomicOutcome) error
	}).commitCreateSession))

	registry.command(MethodMeta{
		Name: SessionsUpdate, GoName: "UpdateSession",
		Errors: pluginProviderErrors(protocol.ErrSessionNotFound.Error(), protocol.ErrRevisionConflict.Error(), protocol.ErrWorkspaceUnavailable.Error(),
			protocol.ErrBindingInvalid.Error(), protocol.ErrIsolationUnavailable.Error(), protocol.ErrBindingLocked.Error()),
		CapabilityRules: []CapabilityRule{
			{When: []FieldCondition{{Field: "workspaceId", Operator: OperatorPresent}}, Requires: []string{protocol.FeatureRelocate}},
		},
	}, func(service interface {
		UpdateSession(context.Context, protocol.UpdateSessionRequest) (*protocol.Session, error)
	}, ctx context.Context, request protocol.UpdateSessionRequest) (*protocol.Session, error) {
		return service.UpdateSession(ctx, request)
	}).withOwnedReplay(atomicReplay((interface {
		commitUpdateSession(context.Context, protocol.UpdateSessionRequest, atomicOutcome) error
	}).commitUpdateSession))

	registry.command(MethodMeta{
		Name: SessionsDelete, GoName: "DeleteSession",
		Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrRevisionConflict.Error(), protocol.ErrMaintenancePending.Error(), protocol.ErrSessionBusy.Error()},
	}, func(service interface {
		DeleteSession(context.Context, protocol.DeleteSessionRequest) (*protocol.Removed, error)
	}, ctx context.Context, request protocol.DeleteSessionRequest) (*protocol.Removed, error) {
		return service.DeleteSession(ctx, request)
	}).withOwnedReplay(atomicReplay((interface {
		commitDeleteSession(context.Context, protocol.DeleteSessionRequest, atomicOutcome) error
	}).commitDeleteSession))

	git := requires(protocol.FeatureGit)
	registry.query(MethodMeta{
		Name: "history.preview", GoName: "PreviewSessionFork", CapabilityRules: git,
		Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrRunNotFound.Error(),
			protocol.ErrWorkspaceUnavailable.Error(), protocol.ErrRevisionConflict.Error(), protocol.ErrVcsUnavailable.Error()},
	}, func(service interface {
		PreviewSessionFork(context.Context, protocol.PreviewSessionForkRequest) (*protocol.SessionForkPreview, error)
	}, ctx context.Context, in protocol.PreviewSessionForkRequest) (*protocol.SessionForkPreview, error) {
		return service.PreviewSessionFork(ctx, in)
	})

	registry.requiredReplayCommand(MethodMeta{
		Name: sessionsFork, GoName: "ForkSession",
		Result:          reflect.TypeFor[*protocol.Session](),
		CapabilityRules: []CapabilityRule{{When: []FieldCondition{{Field: "worktree", Operator: OperatorPresent}}, Requires: []string{protocol.FeatureGit}}},
		Errors: pluginProviderErrors(
			protocol.ErrSessionNotFound.Error(),
			protocol.ErrRunNotFound.Error(),
			protocol.ErrRevisionConflict.Error(),
			protocol.ErrSessionBusy.Error(), protocol.ErrWorkspaceUnavailable.Error(), protocol.ErrVcsUnavailable.Error(),
		),
	}, (*Handler).replayFork)

	registry.requiredReplayCommand(MethodMeta{
		Name: sessionsRollback, GoName: "RollbackSession",
		Result: reflect.TypeFor[*protocol.RollbackSessionResponse](),
		Errors: []string{protocol.ErrSessionNotFound.
			Error(), protocol.ErrRunNotFound.
			Error(), protocol.ErrSessionBusy.
			Error(), protocol.ErrRevisionConflict.
			Error(), protocol.ErrCheckpointUnavailable.
			Error(), protocol.ErrCheckpointConflict.
			Error(),
		},
		CapabilityRules: []CapabilityRule{
			{
				When:     []FieldCondition{{Field: restoreTypeField, Operator: OperatorEquals, Value: string(protocol.RestoreFiles)}},
				Requires: []string{protocol.FeatureCheckpoints},
			},
			{
				When:     []FieldCondition{{Field: restoreTypeField, Operator: OperatorEquals, Value: string(protocol.RestoreBoth)}},
				Requires: []string{protocol.FeatureCheckpoints},
			},
		},
	}, (*Handler).replayRollback)

	registry.query(MethodMeta{
		Name: sessionsExport, GoName: "ExportSession",
		Errors:          pluginProviderErrors(protocol.ErrSessionNotFound.Error(), protocol.ErrSessionBusy.Error(), protocol.ErrExportTooLarge.Error()),
		CapabilityRules: requires(protocol.FeatureSessionExport),
	}, func(service interface {
		ExportSession(context.Context, protocol.ExportSessionRequest) (*protocol.ExportSessionResponse, error)
	}, ctx context.Context, request protocol.ExportSessionRequest) (*protocol.ExportSessionResponse, error) {
		return service.ExportSession(ctx, request)
	})

	registry.command(MethodMeta{
		Name: SessionsImport, GoName: "ImportSession",
		Errors:          []string{protocol.ErrSessionBusy.Error(), protocol.ErrExportTooLarge.Error(), protocol.ErrWorkspaceUnavailable.Error()},
		CapabilityRules: requires(protocol.FeatureSessionExport),
	}, func(service interface {
		importSession(context.Context, protocol.ImportSessionRequest) (*protocol.ImportSessionResponse, error)
	}, ctx context.Context, request protocol.ImportSessionRequest) (*protocol.ImportSessionResponse, error) {
		return service.importSession(ctx, request)
	}).withOwnedReplay(atomicReplay((interface {
		commitImportSession(context.Context, protocol.ImportSessionRequest, atomicOutcome) error
	}).commitImportSession))
}
