package scheduling

import (
	"context"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
)

type RunReference struct {
	SessionID string `json:"sessionId"`
	RunID     string `json:"runId"`
}

func NewRunReference(request schedule.RunRequest) RunReference {
	return RunReference{SessionID: request.SessionID().String(), RunID: request.RunID().String()}
}

type RunAdmission interface {
	Admit(context.Context, schedule.RunRequest) error
}

type DispatchStore interface {
	AcceptRun(context.Context, schedule.RunRequest) error
}

func Dispatch(ctx context.Context, request schedule.RunRequest, runs RunAdmission, store DispatchStore) (RunReference, error) {
	if err := runs.Admit(ctx, request); err != nil {
		return RunReference{}, err
	}
	if err := store.AcceptRun(ctx, request); err != nil {
		return RunReference{}, err
	}
	return NewRunReference(request), nil
}
