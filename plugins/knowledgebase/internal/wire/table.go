package wire

import "github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"

const ReadTable = "flame.knowledgebase/read-table.v1"

type TableInput struct {
	Project string `json:"project,omitzero"`
	ToolTableInput
}

type ToolTableInput struct {
	ID       string `json:"id" jsonschema:"minLength=1,maxLength=128"`
	Revision int64  `json:"revision" jsonschema:"minimum=1"`
	knowledge.TableSelection
}

type TableRead struct {
	Document knowledge.Header `json:"document"`
	knowledge.Table
}
