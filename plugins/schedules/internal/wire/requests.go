package wire

import (
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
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

// A catalog record extends the definition fields with run evidence. Embedding
// Snapshot itself would promote its standalone JSON codec and drop the evidence.
type CatalogDefinition schedule.Snapshot

type CatalogEntry struct {
	CatalogDefinition
	LatestRun *scheduling.RunReference `json:"latestRun,omitzero"`
}

type Page struct {
	Rows       []CatalogEntry `json:"rows"`
	NextCursor string         `json:"nextCursor"`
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
