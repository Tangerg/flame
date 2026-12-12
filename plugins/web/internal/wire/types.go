package wire

import (
	"time"

	"github.com/Tangerg/flame/plugins/web/internal/capture"
	"github.com/Tangerg/scope/jsonschema"
)

type SearchResponse struct {
	Query   string         `json:"query"`
	Results []SearchResult `json:"results"`
}

type SearchResult struct {
	Title         string    `json:"title"`
	URL           string    `json:"url"`
	Snippet       string    `json:"snippet"`
	FaviconURL    string    `json:"favicon_url,omitempty"`
	PublishedTime time.Time `json:"published_time,omitzero"`
	Source        string    `json:"source,omitempty"`
}

type BrowseInput struct {
	SnapshotID string `json:"snapshotId" jsonschema:"minLength=64,maxLength=64" jsonschema_description:"Snapshot ID returned by web_fetch."`
	Offset     int64  `json:"offset" jsonschema:"minimum=0" jsonschema_description:"Start at the previous result's next_offset, or 0 to reread the beginning."`
	Limit      int64  `json:"limit,omitzero" jsonschema:"minimum=1" jsonschema_description:"Maximum number of Unicode characters to return. Defaults to the page limit of 8192."`
}

func (BrowseInput) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"limit": {Maximum: new(float64(capture.MaxPageRunes))},
	}}
}
