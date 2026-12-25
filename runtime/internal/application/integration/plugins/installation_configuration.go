package plugins

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (c *Coordinator) Configure(ctx context.Context, target InstallationTarget, release framevalue.Digest, configuration plugin.Configuration, reply operation.Reply[Inspection]) error {
	before, err := c.target(ctx, target, release)
	if err != nil {
		return err
	}
	next := before
	next.Installation, err = before.Installation.Configure(before.Selected, configuration)
	if err != nil {
		return err
	}
	if before.Installation.SameConfiguration(next.Installation) {
		return c.unchanged(ctx, before, reply)
	}
	return c.commitReleaseChange(ctx, before, next, reply)
}
