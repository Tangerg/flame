package wire

import (
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"

	"github.com/Tangerg/scope/jsonschema"
)

type ImportInput struct {
	Content          knowledge.Content `json:"content"`
	ExpectedRevision int64             `json:"expectedRevision" jsonschema:"minimum=0"`
}

const ImportPDF = "flame.knowledgebase/import-pdf.v1"
const CorrectPDF = "flame.knowledgebase/correct-pdf-page.v1"

type ImportPDFInput struct {
	Project          string       `json:"project" jsonschema:"minLength=1,maxLength=256"`
	ID               string       `json:"id" jsonschema:"minLength=1,maxLength=128"`
	ExpectedRevision int64        `json:"expectedRevision" jsonschema:"minimum=0"`
	Source           PDFReference `json:"source"`
	FirstPageText    string       `json:"firstPageText,omitzero"`
}

func (ImportPDFInput) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"firstPageText": knowledge.Content{}.JSONSchemaConstraints().Properties["text"],
	}}
}

type PDFReference struct {
	InstallationID string `json:"installationId" jsonschema:"minLength=1,maxLength=256"`
	ID             string `json:"id" jsonschema:"pattern=^[a-f0-9]{64}$"`
	Revision       string `json:"revision" jsonschema:"pattern=^[a-f0-9]{64}$"`
	Render         string `json:"render" jsonschema:"pattern=^[a-f0-9]{64}$"`
}

type CorrectPDFInput struct {
	Project          string `json:"project" jsonschema:"minLength=1,maxLength=256"`
	ID               string `json:"id" jsonschema:"minLength=1,maxLength=128"`
	ExpectedRevision int64  `json:"expectedRevision" jsonschema:"minimum=1"`
	Page             int    `json:"page" jsonschema:"minimum=1"`
	Text             string `json:"text"`
}

func (CorrectPDFInput) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"text": knowledge.Content{}.JSONSchemaConstraints().Properties["text"],
	}}
}

type DocumentInput struct {
	ID               string `json:"id" jsonschema:"minLength=1"`
	ExpectedRevision int64  `json:"expectedRevision" jsonschema:"minimum=1"`
}

// Every read sees the shared library plus, when Project is set, that Project's
// own documents.
type ListInput struct {
	Project string `json:"project,omitzero"`
}

const Read = "flame.knowledgebase/read.v2"
const Search = "flame.knowledgebase/search.v2"

type ReadInput struct {
	Project string `json:"project,omitzero"`
	ReadSelection
}

func (ReadInput) JSONSchemaConstraints() jsonschema.Constraints {
	return ToolReadInput{}.JSONSchemaConstraints()
}

type ReadSelection struct {
	ID       string                 `json:"id" jsonschema:"minLength=1"`
	Revision int64                  `json:"revision,omitzero" jsonschema:"minimum=1"`
	Page     int                    `json:"page,omitzero" jsonschema:"minimum=1"`
	Range    *knowledge.SourceRange `json:"range,omitzero"`
}

// Model Tools read within the Run's captured Project, never one named in
// arguments. Tool inputs are separate types to keep model guidance out of the
// published contract.
type ToolReadInput struct {
	ID       string                 `json:"id" jsonschema:"minLength=1" jsonschema_description:"Document id from knowledgebase_list_documents or knowledgebase_search."`
	Revision int64                  `json:"revision,omitzero" jsonschema:"minimum=1" jsonschema_description:"Document revision to read, such as one cited in a search result or research claim. Defaults to the current revision."`
	Page     int                    `json:"page,omitzero" jsonschema:"minimum=1" jsonschema_description:"Page to read in full, numbered from 1. Omit both page and range to get the overview."`
	Range    *knowledge.SourceRange `json:"range,omitzero" jsonschema_description:"Lines of one page to read, as page, firstLine and lastLine (inclusive, numbered from 1), plus firstColumn and lastColumn to select characters on a single line. Use instead of page."`
}

func (ToolReadInput) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"id": {MaxLength: new(uint64(knowledge.MaxIDRunes))},
	}}
}

type DocumentRead struct {
	Document  knowledge.Header `json:"document"`
	Text      string           `json:"text"`
	Page      int              `json:"page,omitzero"`
	Pages     int              `json:"pages"`
	PageLines int              `json:"pageLines,omitzero"`
}

func (DocumentInput) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"id": {MaxLength: new(uint64(knowledge.MaxIDRunes))},
	}}
}

type MoveInput struct {
	ID               string `json:"id" jsonschema:"minLength=1,maxLength=128"`
	ExpectedRevision int64  `json:"expectedRevision" jsonschema:"minimum=1"`
	Project          string `json:"project" jsonschema:"minLength=1"`
	TargetProject    string `json:"targetProject" jsonschema:"minLength=1"`
}

type SearchInput struct {
	Query   string `json:"query" jsonschema:"minLength=1"`
	Limit   int    `json:"limit" jsonschema:"minimum=1"`
	Project string `json:"project,omitzero"`
}

func (SearchInput) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"query": {MaxLength: new(uint64(knowledge.MaxQueryRunes))},
		"limit": {Maximum: new(float64(knowledge.MaxResults))},
	}}
}

type ToolSearchInput struct {
	Query string `json:"query" jsonschema:"minLength=1" jsonschema_description:"What to look for, in natural language."`
	Limit int    `json:"limit" jsonschema:"minimum=1" jsonschema_description:"Maximum number of passages to return, from 1 to 8."`
}

func (ToolSearchInput) JSONSchemaConstraints() jsonschema.Constraints {
	return SearchInput{}.JSONSchemaConstraints()
}
