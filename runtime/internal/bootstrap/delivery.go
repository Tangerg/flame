package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

type runtimeApplication struct {
	pluginsReady     <-chan struct{}
	pluginControl    http.Handler
	delivery         delivery.HandlerConfig
	sessions         *sessions.Coordinator
	retirer          *sessions.ResourceRetirer
	admissions       *ownership.Gate
	workers          runtimeWorkers
	modelInvocations *persistence.ModelInvocationStore
	callbacks        *pluginmcp.Callbacks
	modelCallbacks   []pluginmcp.Callback
	// recoverUncertainExecutions queries live plugin sessions, which cannot be served until publishCallbacks,
	// so its owner must invoke it only after that.
	recoverUncertainExecutions func(context.Context) error
}

type runtimeWorkers struct {
	recovery          *ownership.RecoveryCoordinator
	resumeMaintenance func(context.Context)
	followReleases    func(context.Context)
}

func (h *runtimeApplication) recoverStartup(ctx context.Context) error {
	if err := h.delivery.WorktreeForks.Recover(ctx, h.delivery.GitAvailable); err != nil {
		return err
	}
	if err := h.retirer.RecoverPending(ctx, h.admissions); err != nil {
		return err
	}
	if err := h.delivery.WorkspaceSkills.RecoverPendingMove(ctx); err != nil {
		return err
	}
	if err := h.sessions.RecoverWorkspaceMutations(ctx); err != nil {
		return err
	}
	// Published callbacks can admit endpoint calls from the current process.
	return h.modelInvocations.RecoverInterruptedEndpoints(ctx, time.Now().UTC())
}

func (h *runtimeApplication) newDeliveryHandler(
	info protocol.ServerInfo,
) (*delivery.Handler, error) {
	cfg := h.delivery
	cfg.ServerInfo = info
	return delivery.NewHandler(cfg)
}

func (i *Instance) bindEndpoint(handler *delivery.Handler, store operation.ReplayStore, validateDirectory func() error) error {
	endpoint, err := delivery.NewEndpoint(handler, delivery.EndpointConfig{
		IdempotencyStore: store,
		Lifetime:         i.lifetime.context,
		ValidateStorage:  validateDirectory,
	})
	if err != nil {
		return err
	}
	i.lifetime.delivery = endpoint
	return nil
}

func (i *Instance) publishCallbacks() error {
	rpc, err := runtimehttp.NewRPCHandler(i.Endpoint())
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	runtimehttp.RegisterCallbackEndpoints(mux, rpc)
	return i.application.callbacks.PublishRPC(mux, i.application.modelCallbacks...)
}

func (h *runtimeApplication) startWorkers(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-ctx.Done():
			return
		case <-h.pluginsReady:
		}
		var workers sync.WaitGroup
		workers.Go(func() { h.runRecovery(ctx) })
		workers.Go(func() { h.workers.followReleases(ctx) })
		workers.Wait()
	}()
	return done
}

func (h *runtimeApplication) runRecovery(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if err := h.recoverUncertainExecutions(ctx); err == nil {
			break
		} else if ctx.Err() == nil && !errors.Is(err, errStartupRunRecoveryPending) {
			slog.ErrorContext(ctx, "runtime: original startup recovery is pending", telemetry.Error(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
	h.workers.resumeMaintenance(ctx)
	h.workers.recovery.RunWorker(ctx)
}
