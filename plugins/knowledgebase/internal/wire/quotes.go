package wire

import "github.com/Tangerg/flame/plugins/knowledgebase/contracts/quotes"

const CompareQuotes = "flame.knowledgebase/compare-quotes.v2"

type SupplierQuote struct {
	Label       string           `json:"label" jsonschema:"minLength=1,maxLength=120"`
	Price       MaterialCitation `json:"price"`
	TermsSource MaterialCitation `json:"termsSource"`
	Terms       quotes.Terms     `json:"terms"`
}

type QuoteSelection struct {
	AnalysisInstallation string          `json:"analysisInstallation" jsonschema:"minLength=1,maxLength=256"`
	Basis                quotes.Basis    `json:"basis"`
	Offers               []SupplierQuote `json:"offers" jsonschema:"minItems=2,maxItems=8"`
}

type QuoteComparisonInput struct {
	Project string `json:"project" jsonschema:"minLength=1"`
	QuoteSelection
}

type SupplierComparison struct {
	Label         string         `json:"label"`
	Evidence      *ClaimEvidence `json:"evidence,omitempty"`
	TermsEvidence *ClaimEvidence `json:"termsEvidence,omitempty"`
	State         ClaimState     `json:"state"`
	Calculation   *quotes.Line   `json:"calculation,omitempty"`
}

type QuoteComparison struct {
	Basis   quotes.Basis         `json:"basis"`
	Rows    []SupplierComparison `json:"rows"`
	Rule    string               `json:"rule,omitempty"`
	Summary *quotes.Summary      `json:"summary,omitempty"`
}
