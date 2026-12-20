package bootstrap

import (
	"context"
	"log/slog"

	adapterhooks "github.com/Tangerg/flame/runtime/internal/adapter/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

func newHookResolver(userHome string, trust hooks.TrustStore, source adapterhooks.Source) (*adapterhooks.Resolver, error) {
	return adapterhooks.NewResolver(userHome, trust, source,
		func(ctx context.Context, source string, err error) {
			slog.ErrorContext(ctx, "hooks: command failed", slog.Any("source", source), telemetry.Error(err))
		},
	)
}
