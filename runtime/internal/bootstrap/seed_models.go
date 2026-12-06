package bootstrap

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/config"
)

func seedModelSettings(ctx context.Context, stores *persistence.Bundle, settings config.Settings) error {
	if len(settings.ProviderSeeds) == 0 && !settings.UtilityRole.Configured() {
		return nil
	}
	return stores.Transactor(ctx, func(tx context.Context) error {
		for _, entry := range settings.ProviderSeeds {
			if err := stores.Providers.Seed(tx, entry); err != nil {
				return err
			}
		}
		if !settings.UtilityRole.Configured() {
			return nil
		}
		_, present, err := stores.UtilityRole.Load(tx)
		if err != nil || present {
			return err
		}
		return stores.UtilityRole.Save(tx, settings.UtilityRole)
	})
}
