package main

import (
	"errors"

	flamemodel "github.com/Tangerg/flame/packages/go-sdk/model"
	"github.com/Tangerg/flame/packages/go-sdk/pagination"
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
)

func classify(err error) (string, bool) {
	switch {
	case flamemodel.IsInvalid(err):
		return "model_input", true
	case errors.Is(err, scheduling.ErrWorkspaceUnavailable):
		return "workspace", true
	case errors.Is(err, schedule.ErrNotFound):
		return "not_found", true
	case errors.Is(err, schedule.ErrInvalidID):
		return "invalid_id", true
	case errors.Is(err, schedule.ErrInvalidProject):
		return "invalid_project", true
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
