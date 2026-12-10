package backend

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framehost "github.com/Tangerg/frame/sdk/go/host"
)

// ValidateCapturedBindingUnder admits an execution's captured binding while
// its caller holds the Frame admission.
func (b *Backends) ValidateCapturedBindingUnder(ctx context.Context, activation plugin.Activation) error {
	host := b.config.Host
	if err := host.Admission().CheckAdmitted(ctx); err != nil {
		return err
	}
	if err := activation.Validate(); err != nil {
		return err
	}
	if live := b.liveFor(activation); live != nil && live.plan.Valid() {
		binding, err := host.ValidatePlanUnder(ctx, live.plan)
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
		for _, observed := range host.Observations() {
			if observed.ID == live.id && observed.State == framehost.Ready {
				return nil
			}
		}
		return framehost.ErrStaleBinding
	}
	permission := b.config.Permission
	permission.mu.Lock()
	grant := permission.scope
	permission.mu.Unlock()
	binding, err := permission.Read(ctx, activation.Identity().String(), grant)
	if err != nil {
		return err
	}
	return host.ValidateBindingUnder(ctx, binding)
}

func (b *Backends) liveFor(activation plugin.Activation) *instance {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, current := range b.entries {
		if current.live != nil && current.live.activation.Equal(activation) {
			return current.live
		}
	}
	return nil
}
