package scheduling

import (
	"context"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
)

type RunAdmission interface {
	Admit(context.Context, schedule.RunRequest) error
}

type DispatchStore interface {
	AcceptRun(context.Context, schedule.RunRequest) error
}

func Dispatch(ctx context.Context, request schedule.RunRequest, runs RunAdmission, store DispatchStore) (schedule.RunReference, error) {
	if err := runs.Admit(ctx, request); err != nil {
		return schedule.RunReference{}, err
	}
	if err := store.AcceptRun(ctx, request); err != nil {
		return schedule.RunReference{}, err
	}
	return schedule.NewRunReference(request), nil
}
