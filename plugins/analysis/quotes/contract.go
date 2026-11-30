package quotes

//go:generate sh -c "go run ./cmd/descriptor > ../package/io.github.tangerg.flame/contracts/quotes.generated.json"
//go:generate cp ../package/io.github.tangerg.flame/contracts/quotes.generated.json ../../knowledgebase/package/io.github.tangerg.flame/contracts/quotes.generated.json

import (
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/frame"
)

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
	method, err := pluginmcp.NewMethod[Input, Result](frame.MethodConfig{
		Name: Normalize, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Normalize cited decimal prices by tax, exchange rate and common quantity; summarize the spread across comparable offers.",
	})
	if err != nil {
		return nil, nil, err
	}
	capability, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.quote-comparison.v1", Scope: extension.ScopeInstallation, Composition: plugincontract.Collection,
	}, method.Descriptor())
	return capability, method, err
}
