package bootstrap

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
)

func seedModelSettings(ctx context.Context, stores *persistence.Bundle, settings config.Settings) error {
	// Startup still holds the exclusive directory lease. A reopened store may
	// permit reads while Frame recovers, so existing settings require no write.
	var providers []provider.Provider
	for _, seed := range settings.ProviderSeeds {
		_, present, err := stores.Providers.Get(ctx, seed.ID())
		if err != nil {
			return err
		}
		if !present {
			providers = append(providers, seed)
		}
	}
	utility := settings.UtilityRole
	if utility.Configured() {
		_, present, err := stores.UtilityRole.Load(ctx)
		if err != nil {
			return err
		}
		if present {
			utility = modelref.Role{}
		}
	}
	if len(providers) == 0 && !utility.Configured() {
		return nil
	}
	return stores.Transactor(ctx, func(tx context.Context) error {
		for _, entry := range providers {
			if err := stores.Providers.Seed(tx, entry); err != nil {
				return err
			}
		}
		if utility.Configured() {
			return stores.UtilityRole.Save(tx, utility)
		}
		return nil
	})
}
