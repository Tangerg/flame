package pluginservices

import (
	"context"
	"sync"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/modelprovider"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/google/uuid"
)

type providerUse struct {
	owner          *ModelProviders
	binding        plugins.ContributionBinding
	handle         modelprovider.Handle
	requestMethods []string
	lifetime       context.Context
	cancel         context.CancelCauseFunc

	mu    sync.Mutex
	phase providerUsePhase
	calls sync.WaitGroup

	// Retirement waits for the provider while new calls can still read the phase.
	retirementMu         sync.Mutex
	retirementInvocation framecall.Invocation
}

type providerUsePhase uint8

const (
	providerUseActive providerUsePhase = iota
	providerUseRetiring
	providerUseRetired
)

func (u *providerUse) enter(ctx context.Context) (context.Context, func(), error) {
	u.mu.Lock()
	if u.phase != providerUseActive || u.lifetime.Err() != nil {
		u.mu.Unlock()
		return nil, nil, pluginmcp.ErrStaleCall
	}
	u.calls.Add(1)
	u.mu.Unlock()
	calling, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(u.lifetime, func() { cancel(context.Cause(u.lifetime)) })
	return calling, func() { stop(); cancel(nil); u.calls.Done() }, nil
}

func (u *providerUse) Close(ctx context.Context) error {
	u.retirementMu.Lock()
	defer u.retirementMu.Unlock()
	u.mu.Lock()
	if u.phase == providerUseRetired {
		u.mu.Unlock()
		return nil
	}
	u.phase = providerUseRetiring
	u.mu.Unlock()
	u.cancel(pluginmcp.ErrStaleCall)
	u.calls.Wait()
	if err := u.retireHandle(ctx); err != nil {
		return err
	}
	u.mu.Lock()
	u.phase = providerUseRetired
	u.mu.Unlock()
	u.owner.mu.Lock()
	delete(u.owner.uses, u)
	u.owner.mu.Unlock()
	return nil
}

func (u *providerUse) retireHandle(ctx context.Context) error {
	if u.handle.ID == "" {
		return nil
	}
	method, err := modelprovider.CloseMethod()
	if err != nil {
		return err
	}
	// Release may outlive the caller. The original invocation binds both the
	// retry and its receipt to the same captured handle and installation.
	ctx = context.WithoutCancel(ctx)
	if u.retirementInvocation.ID == "" {
		ctx, err = providerContext(ctx, u.binding, uuid.NewString())
		if err != nil {
			return err
		}
		u.retirementInvocation, err = pluginmcp.InvocationFromContext(ctx)
	} else {
		ctx, err = pluginmcp.WithInvocation(ctx, u.retirementInvocation)
	}
	if err != nil {
		return err
	}
	_, err = callBoundProvider(ctx, u, method, u.retirementInvocation.ID, u.handle)
	return err
}
