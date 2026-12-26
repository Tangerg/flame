package delivery

import (
	"context"
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	BackendsList    Name = "backends.list"
	BackendsRestart Name = "backends.restart"
)

func registerBackends(r *Registry) {
	r.query(MethodMeta{Name: BackendsList, GoName: "ListBackends", CapabilityRules: requires(protocol.FeaturePlugins)}, (*Handler).ListBackends)
	r.command(MethodMeta{
		Name: BackendsRestart, GoName: "RestartBackend", Result: reflect.TypeFor[*protocol.BackendStatus](),
		CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrNotFound},
	}, atomicReplay((*Handler).commitBackendRestart))
}

var backendStates = wireVocabulary[plugins.BackendState, protocol.BackendState]{
	{plugins.BackendIdle, protocol.BackendIdle},
	{plugins.BackendStarting, protocol.BackendStarting},
	{plugins.BackendRunning, protocol.BackendRunning},
	{plugins.BackendFailed, protocol.BackendFailed},
}

func presentBackendStatus(status plugins.BackendStatus) protocol.BackendStatus {
	return protocol.BackendStatus{InstallationID: status.InstallationID.String(), State: backendStates.mustWire(status.State)}
}

func (s *Handler) ListBackends(ctx context.Context, in protocol.PageQuery) (*protocol.Page[protocol.BackendStatus], error) {
	statuses, err := s.plugins.Backends(ctx)
	if err != nil {
		return nil, err
	}
	return catalogPage(ctx, s, presentAll(statuses, presentBackendStatus), BackendsList, in, nil, func(v protocol.BackendStatus) string { return v.InstallationID })
}

func (s *Handler) commitBackendRestart(ctx context.Context, in protocol.RestartBackendRequest, outcome atomicOutcome) error {
	id, err := parseInstallationID(in.InstallationID)
	if err != nil {
		return err
	}
	reply := atomicReply(outcome.complete, func(status plugins.BackendStatus) ([]byte, error) {
		return encodeAtomicResult(outcome.method, new(presentBackendStatus(status)))
	})
	return wirePluginError(s.plugins.RestartBackend(ctx, id, reply))
}
