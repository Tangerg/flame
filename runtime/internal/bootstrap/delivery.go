package bootstrap

import (
	"context"
	"net/http"
	"sync"
	"time"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	frame "github.com/Tangerg/frame/sdk/go"
)

type runtimeApplication struct {
	pluginsReady      <-chan struct{}
	pluginControl     http.Handler
	delivery          delivery.Config
	retirer           *sessions.ResourceRetirer
	admissions        *ownership.Gate
	workers           runtimeWorkers
	modelCalls        *persistence.ModelCallStore
	hostUnits         *backendadapter.Host
	publishedServices []frame.Implementation
	// recoverUncertainExecutions queries live backends, whose host units open
	// only in publishHostServices, so its owner must invoke it only after that.
	recoverUncertainExecutions func(context.Context) error
}

type runtimeWorkers struct {
	expireStagedContent func(context.Context)
	recovery            *ownership.RecoveryCoordinator
	maintainRuns        func(context.Context)
	followReleases      func(context.Context)
}

func (a *runtimeApplication) recoverStartup(ctx context.Context) error {
	if err := a.delivery.WorktreeForks.Recover(ctx); err != nil {
		return err
	}
	if err := a.retirer.RecoverPending(ctx, a.admissions); err != nil {
		return err
	}
	if err := a.delivery.WorkspaceSkills.RecoverPendingMove(ctx); err != nil {
		return err
	}
	if err := a.delivery.Sessions.RecoverWorkspaceMutations(ctx); err != nil {
		return err
	}
	return a.modelCalls.SettleInterrupted(ctx, time.Now().UTC())
}

func (i *Instance) bindEndpoint(build string) error {
	endpoint, err := delivery.NewEndpoint(i.lifetime.context, build, i.application.delivery)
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
		workers.Go(func() { h.workers.recovery.RunWorker(ctx, h.recoverUncertainExecutions) })
		workers.Go(func() { h.workers.maintainRuns(ctx) })
		workers.Go(func() { h.workers.followReleases(ctx) })
	}()
}
