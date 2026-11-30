package wire

const (
	ImportSales = "flame.analysis/import-sales.v1"
	ListSales   = "flame.analysis/list-sales.v1"
	ReadSales   = "flame.analysis/read-sales.v1"
	RunSales    = "flame.analysis/run-sales.v1"
	ListResults = "flame.analysis/list-sales-results.v1"
	ReadResult  = "flame.analysis/read-sales-result.v1"
)

type ProjectInput struct {
	Project string `json:"project" jsonschema:"minLength=1,maxLength=256"`
}

type DatasetRef struct {
	ProjectInput
	DatasetID string `json:"datasetId" jsonschema:"minLength=1,maxLength=128"`
}

type ExactDataset struct {
	DatasetRef
	Revision int64 `json:"revision" jsonschema:"minimum=1"`
}

type ImportInput struct {
	DatasetRef
	ExpectedRevision int64  `json:"expectedRevision" jsonschema:"minimum=0"`
	Filename         string `json:"filename" jsonschema:"minLength=1,maxLength=256"`
	CSV              string `json:"csv" jsonschema:"minLength=1,maxLength=65536"`
}

type Dataset struct {
	DatasetID string  `json:"datasetId"`
	Revision  int64   `json:"revision"`
	Filename  string  `json:"filename"`
	SHA256    string  `json:"sha256"`
	Rows      int     `json:"rows"`
	Issues    []Issue `json:"issues"`
}

type Issue struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

type Source struct {
	Dataset Dataset `json:"dataset"`
	CSV     string  `json:"csv"`
}

type Parameters struct {
	CostBasisPoints int64 `json:"costBasisPoints" jsonschema:"minimum=0,maximum=20000"`
}

type RunInput struct {
	ExactDataset
	Parameters Parameters `json:"parameters"`
}

type ResultInput struct {
	ProjectInput
	ResultID string `json:"resultId" jsonschema:"minLength=1,maxLength=128"`
}

type ResultRef struct {
	ID              string     `json:"id"`
	DatasetRevision int64      `json:"datasetRevision"`
	Parameters      Parameters `json:"parameters"`
	FinishedAt      string     `json:"finishedAt"`
}

type Amounts struct {
	Rows           int64 `json:"rows"`
	Revenue        int64 `json:"revenue"`
	Refund         int64 `json:"refund"`
	Cost           int64 `json:"cost"`
	ScenarioCost   int64 `json:"scenarioCost"`
	ScenarioMargin int64 `json:"scenarioMargin"`
}

type Month struct {
	Month string `json:"month"`
	Amounts
}

type Definition struct {
	SQL      string `json:"sql"`
	Digest   string `json:"digest"`
	Units    string `json:"units"`
	Engine   string `json:"engine"`
	Rounding string `json:"rounding"`
	Excluded string `json:"excluded"`
}

type Result struct {
	ID         string     `json:"id"`
	Parameters Parameters `json:"parameters"`
	FinishedAt string     `json:"finishedAt"`
	Dataset    Dataset    `json:"dataset"`
	Definition Definition `json:"definition"`
	Months     []Month    `json:"months"`
	Totals     Amounts    `json:"totals"`
}

type ResultView struct {
	Result  Result `json:"result"`
	Current bool   `json:"current"`
}
