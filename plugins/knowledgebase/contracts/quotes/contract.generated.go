// Code generated from the Analysis quote contract. DO NOT EDIT.
package quotes

import (
	_ "embed"

	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
)

//go:embed descriptor.generated.json
var descriptor string

const Export = "quote-comparison"
const Normalize = "flame.analysis/normalize-quotes.v1"

type Basis struct {
	Currency string `json:"currency" jsonschema:"pattern=^[A-Z]{3}$"`
	Unit     string `json:"unit" jsonschema:"minLength=1,maxLength=48"`
}

type Terms struct {
	Currency       string `json:"currency" jsonschema:"pattern=^[A-Z]{3}$"`
	Rate           string `json:"rate" jsonschema:"minLength=1,maxLength=24" jsonschema_description:"Target currency per source currency unit"`
	CommonQuantity string `json:"commonQuantity" jsonschema:"minLength=1,maxLength=24" jsonschema_description:"Quantity covered by the cited amount, expressed in the selected comparison unit"`
	TaxBasisPoints int64  `json:"taxBasisPoints" jsonschema:"minimum=0,maximum=10000"`
	TaxIncluded    bool   `json:"taxIncluded"`
}

type Quote struct {
	Price string `json:"price"`
	Terms
}

type Input struct {
	Basis
	Quotes []Quote `json:"quotes" jsonschema:"minItems=1,maxItems=8"`
}

type State string

const (
	Comparable   State = "comparable"
	InvalidPrice State = "invalid_price"
	InvalidTerms State = "invalid_terms"
)

func (State) JSONSchemaEnum() []string {
	return []string{string(Comparable), string(InvalidPrice), string(InvalidTerms)}
}

type Line struct {
	State     State  `json:"state"`
	UnitPrice string `json:"unitPrice,omitempty"`
}

type Summary struct {
	Lowest  string `json:"lowest"`
	Highest string `json:"highest"`
	Spread  string `json:"spread"`
}

type Result struct {
	Rule    string   `json:"rule"`
	Lines   []Line   `json:"lines"`
	Summary *Summary `json:"summary,omitempty"`
}

func Contract() (*plugincontract.Capability, *pluginmcp.Method[Input, Result], error) {
	capability, err := plugincontract.ParseCapability([]byte(descriptor))
	if err != nil {
		return nil, nil, err
	}
	method, err := pluginmcp.ImplementMethod[Input, Result](capability, Normalize)
	return capability, method, err
}
