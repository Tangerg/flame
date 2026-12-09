package wire

import "github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"

const ReadTable = "flame.knowledgebase/read-table.v1"

type TableInput struct {
	Project  string `json:"project,omitzero"`
	ID       string `json:"id" jsonschema:"minLength=1,maxLength=128"`
	Revision int64  `json:"revision" jsonschema:"minimum=1"`
	knowledge.TableSelection
}

type ToolTableInput struct {
	ID       string                `json:"id" jsonschema:"minLength=1,maxLength=128" jsonschema_description:"Document id from knowledgebase_list_documents or knowledgebase_search."`
	Revision int64                 `json:"revision" jsonschema:"minimum=1" jsonschema_description:"Document revision the line numbers were read from."`
	Header   knowledge.PageLine    `json:"header" jsonschema_description:"Page and line of the table's header row, numbered from 1."`
	Ranges   []knowledge.LineRange `json:"ranges" jsonschema:"minItems=1,maxItems=100" jsonschema_description:"Lines holding the table rows, each as page, firstLine and lastLine, numbered from 1 and inclusive. List them in page order without overlap."`
}

type TableRead struct {
	Document knowledge.Header `json:"document"`
	knowledge.Table
}
