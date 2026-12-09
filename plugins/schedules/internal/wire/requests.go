package wire

import (
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	List   = "flame.schedules/list.v2"
	Create = "flame.schedules/create.v2"
	Update = "flame.schedules/update.v2"
	Delete = "flame.schedules/delete.v3"
	RunNow = "flame.schedules/runNow.v2"
)

type ListInput struct {
	protocol.PageQuery
	ProjectID string `json:"projectId,omitempty" jsonschema_description:"Only list schedules that start sessions in this Project. Omit to list every schedule."`
}

type Page struct {
	Rows       []schedule.Snapshot `json:"rows"`
	NextCursor string              `json:"nextCursor"`
}

type ItemInput struct {
	ID string `json:"id" jsonschema_description:"Schedule id from schedules_list."`
}

type DeleteInput struct {
	ID               string `json:"id" jsonschema_description:"Schedule id from schedules_list."`
	ExpectedRevision uint64 `json:"expectedRevision" jsonschema_description:"Revision from schedules_list. The call is refused if the schedule changed since."`
}

type DeleteResult struct {
	ID       string `json:"id"`
	Revision uint64 `json:"revision"`
}
