package wire

import "github.com/Tangerg/flame/plugins/schedules/internal/schedule"

const CapabilityReference = "schedules"

const (
	List   = "flame.schedules/list.v2"
	Create = "flame.schedules/create.v2"
	Update = "flame.schedules/update.v2"
	Delete = "flame.schedules/delete.v3"
	RunNow = "flame.schedules/runNow.v2"
)

type ListInput struct {
	Limit     *int   `json:"limit,omitzero" jsonschema:"minimum=1" jsonschema_description:"Maximum schedules per page. Defaults to 100 and is capped at 100."`
	Cursor    string `json:"cursor,omitempty" jsonschema_description:"Use next_cursor from the previous page. Omit for the first page."`
	ProjectID string `json:"projectId,omitempty" jsonschema_description:"Only list the schedules of this project. Omit to list all."`
}

type Page struct {
	Rows       []schedule.Listing `json:"rows"`
	NextCursor string             `json:"nextCursor"`
}

type ItemInput struct {
	ID string `json:"id" jsonschema_description:"Schedule ID from schedules_list."`
}

type UpdateInput struct {
	ID               string `json:"id" jsonschema_description:"Schedule ID from schedules_list."`
	ExpectedRevision uint64 `json:"expectedRevision" jsonschema:"minimum=1" jsonschema_description:"Revision from schedules_list. Read the schedule again if it has changed."`
	schedule.Patch
}

type DeleteInput struct {
	ID               string `json:"id" jsonschema_description:"Schedule ID from schedules_list."`
	ExpectedRevision uint64 `json:"expectedRevision" jsonschema:"minimum=1" jsonschema_description:"Revision from schedules_list. Read the schedule again if it has changed."`
}

type DeleteResult struct {
	ID       string `json:"id"`
	Revision uint64 `json:"revision"`
}
