package bootstrap

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
)

type runtimeApplication struct {
	pluginsReady      <-chan struct{}
	pluginControl     http.Handler
	delivery          delivery.HandlerConfig
	sessions          *sessions.Coordinator
	retirer           *sessions.ResourceRetirer
	admissions        *ownership.Gate
	workers           runtimeWorkers
	modelInvocations  *persistence.ModelInvocationStore
	hostUnits         *backend.Host
	publishedServices []frame.Implementation
	// recoverUncertainExecutions queries live backends, whose host units open
	// only in publishHostServices, so its owner must invoke it only after that.
	recoverUncertainExecutions func(context.Context) error
}

type runtimeWorkers struct {
	expireStagedContent func(context.Context)
	recovery            *ownership.RecoveryCoordinator
	resumeMaintenance   func(context.Context)
	followReleases      func(context.Context)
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

func (i *Instance) publishHostServices() error {
	return i.application.hostUnits.Publish(i.Endpoint(), i.application.publishedServices...)
}

func (i *Instance) startWorkers() {
	h, ctx := i.application, i.lifetime.context
	done := make(chan struct{})
	i.lifetime.workersDone = done
	go func() {
		defer close(done)
		var workers sync.WaitGroup
		defer workers.Wait()
		workers.Go(func() { h.workers.expireStagedContent(ctx) })
		select {
		case <-ctx.Done():
			return
		case <-h.pluginsReady:
		}
		workers.Go(func() { h.runRecovery(ctx) })
		workers.Go(func() { h.workers.followReleases(ctx) })
	}()
}

func (h *runtimeApplication) runRecovery(ctx context.Context) {
	h.workers.recovery.RunWorker(ctx, func(ctx context.Context) error {
		if err := h.recoverUncertainExecutions(ctx); err != nil {
			return err
		}
		h.workers.resumeMaintenance(ctx)
		return nil
	})
}
