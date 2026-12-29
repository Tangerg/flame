package pluginservices

import (
	"context"
	"slices"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	"github.com/Tangerg/scope/core/chat"
)

// heldExchange is what one independent exchange runs with. Its releases stay
// installed until the exchange ends.
type heldExchange struct {
	observers []plugin.ContributionSource
	inputs    []plugin.ContributionSource
	releases  []plugin.Dependency
}

// exchange performs one model call that belongs to no conversation, with the
// input transforms and observers installed now.
func (c *CallComposition) exchange(ctx context.Context, selected modeladapter.Chat, request *chat.Request) (*chat.Response, error) {
	held, err := c.hold(ctx)
	if err != nil {
		return nil, err
	}
	defer c.letGo(held)
	sent, err := selected.PrepareRequest(request)
	if err != nil {
		return nil, err
	}
	sent, err = c.PrepareInput(ctx, held.inputs, selected.Selection(), sent)
	if err != nil {
		return nil, err
	}
	if err := selected.AdmitRequest(ctx, sent); err != nil {
		return nil, err
	}
	return chat.Collect(c.Bind(selected.Streamer(), held.observers).Stream(ctx, sent))
}

func (c *CallComposition) hold(ctx context.Context) (*heldExchange, error) {
	observers, err := c.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	inputs, err := c.ResolveInput(ctx)
	if err != nil {
		return nil, err
	}
	held := &heldExchange{observers: observers, inputs: inputs}
	for _, source := range slices.Concat(observers, inputs) {
		held.releases = append(held.releases, source.Dependency())
	}
	err = c.calls.framework.Admission().Admit(ctx, func(ctx context.Context) error {
		if err := plugins.RequireReleasesUnder(ctx, c.calls.framework, held.releases); err != nil {
			return err
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.held[held] = struct{}{}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return held, nil
}

func (c *CallComposition) letGo(held *heldExchange) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.held, held)
}

// HeldDependencies are the releases that running exchanges still need.
func (c *CallComposition) HeldDependencies() []plugin.Dependency {
	c.mu.Lock()
	defer c.mu.Unlock()
	var values []plugin.Dependency
	for held := range c.held {
		values = append(values, held.releases...)
	}
	return plugin.CompactDependencies(values)
}
