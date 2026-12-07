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
	ProjectID string `json:"projectId,omitempty"`
}

type Page struct {
	Rows       []schedule.Snapshot `json:"rows"`
	NextCursor string              `json:"nextCursor"`
}

type ItemInput struct {
	ID string `json:"id"`
}

type DeleteInput struct {
	ID               string `json:"id"`
	ExpectedRevision uint64 `json:"expectedRevision"`
}

type DeleteResult struct {
	ID       string `json:"id"`
	Revision uint64 `json:"revision"`
}
