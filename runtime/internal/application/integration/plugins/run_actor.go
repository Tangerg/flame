package plugins

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	"github.com/samber/lo"
)

type RunActorAdmission struct{ store Store }

func NewRunActorAdmission(store Store) (*RunActorAdmission, error) {
	if lo.IsNil(store) {
		return nil, errors.New("plugins: actor installation store is required")
	}
	return &RunActorAdmission{store: store}, nil
}

func (a *RunActorAdmission) Admit(ctx context.Context, actor operation.Actor) error {
	snapshot, found, err := a.store.Get(ctx, actor.InstallationID())
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%w: installed Run actor was withdrawn", runs.ErrInstallationChanged)
	}
	if err := actor.CheckInstallation(snapshot); errors.Is(err, plugin.ErrStale) {
		return fmt.Errorf("%w: installed Run actor was withdrawn", runs.ErrInstallationChanged)
	} else if err != nil {
		return err
	}
	return nil
}
