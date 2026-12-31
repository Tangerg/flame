package main

import (
	"errors"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/errkind"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

var (
	errWorkspaceUnavailable = errkind.New("schedules: workspace is unavailable")
	errWithdrawalPending    = errkind.New("schedules: wait for the previous pause to be confirmed before changing this schedule")
)

func classify(err error) (string, bool) {
	switch {
	case flamemodel.IsInvalid(err):
		return "model_input", true
	case errors.Is(err, errWorkspaceUnavailable):
		return "workspace", true
	case errors.Is(err, schedule.ErrNotFound):
		return "not_found", true
	case errors.Is(err, schedule.ErrInvalidID):
		return "invalid_id", true
	case errors.Is(err, schedule.ErrInvalidProject):
		return "invalid_project", true
	case errors.Is(err, errWithdrawalPending):
		return "withdrawal_pending", true
	case errors.Is(err, schedule.ErrRevisionConflict):
		return "revision", true
	case errors.Is(err, pagination.ErrInvalidCursor):
		return "cursor", true
	case errors.Is(err, pagination.ErrInvalidLimit):
		return "limit", true
	case errors.Is(err, schedule.ErrInvalidCron):
		return "invalid_cron", true
	case errors.Is(err, schedule.ErrInvalidTimeZone):
		return "invalid_time_zone", true
	case errors.Is(err, flamemodel.ErrUnsupported):
		return "model", true
	case errors.Is(err, schedule.ErrInstructionsRequired):
		return "instructions", true
	case errors.Is(err, schedule.ErrRevisionRequired):
		return "revision_required", true
	default:
		return "", false
	}
}
