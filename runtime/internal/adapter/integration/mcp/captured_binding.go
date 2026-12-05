package mcp

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framehost "github.com/Tangerg/frame/sdk/go/host"
)

func (p *Pool) ValidateCapturedBindingUnder(ctx context.Context, activation plugin.Activation) error {
	host := p.installed.host
	if err := host.Admission().CheckAdmitted(ctx); err != nil {
		return err
	}
	if err := activation.Validate(); err != nil {
		return err
	}
	if captured, _ := p.capturedObservation(activation); captured != nil && captured.plan.Valid() {
		return validateObservedPlan(ctx, host, captured, activation)
	}
	permission := p.installed.permission
	permission.mu.Lock()
	grant := permission.scope
	permission.mu.Unlock()
	binding, err := permission.Read(ctx, activation.Identity().String(), grant)
	if err != nil {
		return err
	}
	return host.ValidateBindingUnder(ctx, binding)
}

func (p *Pool) capturedObservation(activation plugin.Activation) (observation *installedObservation, open bool) {
	p.inner.mu.Lock()
	defer p.inner.mu.Unlock()
	if p.inner.closed {
		return nil, false
	}
	for _, candidate := range p.inner.sessions {
		if candidate.managed == nil || candidate.close != nil {
			continue
		}
		if candidate.managed.activation.Equal(activation) {
			return candidate.managed, true
		}
	}
	return nil, true
}

func validateObservedPlan(ctx context.Context, host framehost.Host, captured *installedObservation, activation plugin.Activation) error {
	binding, err := host.ValidatePlanUnder(ctx, captured.plan)
	if err != nil {
		return err
	}
	original, err := binding.Canonical()
	if err != nil {
		return err
	}
	if original != activation.Canonical() {
		return framehost.ErrStaleBinding
	}
	for _, instance := range host.Observations() {
		if instance.ID == captured.instanceID && instance.State == framehost.Ready {
			return nil
		}
	}
	return framehost.ErrStaleBinding
}
