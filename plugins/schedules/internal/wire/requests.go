package wire

import (
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

const (
	List   = "flame.schedules/list.v2"
	Create = "flame.schedules/create.v2"
	Update = "flame.schedules/update.v2"
	Delete = "flame.schedules/delete.v3"
	RunNow = "flame.schedules/runNow.v2"
)

type UpdateInput struct {
	ProjectID        *string    `json:"projectId,omitzero"`
	ID               string     `json:"id"`
	ExpectedRevision uint64     `json:"expectedRevision"`
	Title            *string    `json:"title,omitzero"`
	Instructions     *string    `json:"instructions,omitzero"`
	CWD              *string    `json:"cwd,omitzero"`
	Cron             *string    `json:"cron,omitzero"`
	TimeZone         *string    `json:"timeZone,omitzero"`
	Enabled          *bool      `json:"enabled,omitzero"`
	ModelSelection   ModelPatch `json:"modelSelection"`
}

type ListInput struct {
	Cursor    string `json:"cursor"`
	Limit     *int   `json:"limit,omitzero"`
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

type ModelPatch struct {
	Provider        *string `json:"provider,omitzero"`
	Model           *string `json:"model,omitzero"`
	ReasoningEffort *string `json:"reasoningEffort,omitzero"`
}

func (p ModelPatch) Patch() flamemodel.Patch {
	return flamemodel.Patch{Provider: p.Provider, Model: p.Model, ReasoningEffort: p.ReasoningEffort}
}
