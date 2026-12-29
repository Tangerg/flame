package reviews

import (
	"errors"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const AnalyzerPoint = "analyzers"

type Analysis struct {
	Review   Snapshot  `json:"review"`
	Findings []Finding `json:"findings"`
}

type Analyzer struct {
	Title        string `json:"title"`
	Contribution string `json:"contribution"`
}

type Finding struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	ReviewID string `json:"reviewId"`
	Revision int64  `json:"revision"`
}

func (f Finding) Validate(review Snapshot) error {
	bounded := func(text string, limit int) bool { return text != "" && len(text) <= limit && utf8.ValidString(text) }
	if f.ReviewID != review.ID || f.Revision != review.Revision || !bounded(f.Code, 128) || !bounded(f.Message, 4096) {
		return errors.New("reviews: analyzer finding differs from the inspected review or exceeds its bounds")
	}
	return nil
}

type Findings struct {
	Findings []Finding `json:"findings"`
}

type AnalyzerContracts struct {
	Capability *plugincontract.Capability
	Analyze    frame.TypedMethod[Snapshot, Findings]
}

func NewAnalyzerContracts() (AnalyzerContracts, error) {
	method, err := frame.NewTypedMethod[Snapshot, Findings](frame.MethodConfig{
		Name: "io.github.tangerg.flame.examples/reviews.analyze", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Analyze an inspected review snapshot and return findings without changing its records.",
	})
	if err != nil {
		return AnalyzerContracts{}, err
	}
	contract, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "io.github.tangerg.flame.examples/reviews.analyzer", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation}, method.Method())
	if err != nil {
		return AnalyzerContracts{}, err
	}
	return AnalyzerContracts{Capability: contract, Analyze: method}, nil
}

func NewAnalyzerPoint() (*plugincontract.Point, error) {
	schema, err := framevalue.SchemaFor[Analyzer]()
	if err != nil {
		return nil, err
	}
	applicability, err := framevalue.EncodeJSON(map[string]any{
		"type": "object", "required": []string{"attributes"},
		"properties": map[string]any{"attributes": map[string]any{
			"type": "object", "required": []string{"reviewStatus"},
			"properties": map[string]any{"reviewStatus": map[string]any{"const": string(Open)}},
		}},
	})
	if err != nil {
		return nil, err
	}
	return plugincontract.AdmitPoint(plugincontract.PointDescriptor{Protocol: plugincontract.Protocol, Reference: "io.github.tangerg.flame.examples/reviews.analyzers", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation, Optional: true, Ordering: plugincontract.CanonicalKeys, Value: schema, Applicability: applicability.Bytes()})
}
