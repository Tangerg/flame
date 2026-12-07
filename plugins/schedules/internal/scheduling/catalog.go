package scheduling

import "github.com/Tangerg/flame/plugins/schedules/internal/schedule"

type CatalogEntry struct {
	Definition schedule.Schedule
	LatestRun  *RunReference
}
