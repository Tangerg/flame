package researchartifact

import (
	"sync"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Request struct {
	Project   string     `json:"project" jsonschema:"minLength=1,maxLength=256"`
	Revisions []Revision `json:"revisions" jsonschema:"minItems=1,maxItems=256"`
}

type Revision struct {
	ID       string `json:"id" jsonschema:"pattern=^[a-f0-9]{64}$"`
	Revision string `json:"revision" jsonschema:"pattern=^[a-f0-9]{64}$"`
}

type Evidence struct {
	Available      bool   `json:"available"`
	Title          string `json:"title,omitempty"`
	Format         string `json:"format,omitempty"`
	AcceptedSHA256 string `json:"acceptedSha256,omitempty"`
	Head           string `json:"head,omitempty"`
}

type PDFRequest struct {
	Project  string `json:"project" jsonschema:"minLength=1,maxLength=256"`
	ID       string `json:"id" jsonschema:"pattern=^[a-f0-9]{64}$"`
	Revision string `json:"revision" jsonschema:"pattern=^[a-f0-9]{64}$"`
	Render   string `json:"render" jsonschema:"pattern=^[a-f0-9]{64}$"`
}

type PDFExtraction struct {
	Available bool     `json:"available"`
	Title     string   `json:"title,omitempty"`
	Text      string   `json:"text,omitempty"`
	Pages     uint16   `json:"pages,omitempty"`
	Gaps      []uint16 `json:"gaps,omitempty"`
	Truncated bool     `json:"truncated,omitempty"`
}

type Methods struct {
	Read       frame.TypedMethod[Request, []Evidence]
	ExtractPDF frame.TypedMethod[PDFRequest, PDFExtraction]
}

func Contract() (*plugincontract.Capability, Methods, error) {
	owner, err := published()
	if err != nil {
		return nil, Methods{}, err
	}
	return &owner.capability, owner.methods, nil
}

type publication struct {
	capability plugincontract.Capability
	methods    Methods
}

var published = sync.OnceValues(func() (publication, error) {
	read, err := frame.NewTypedMethod[Request, []Evidence](frame.MethodConfig{
		Name: "flame.research-artifact/read.v2", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Verify exact document revisions in one Project. Return one result per selection in request order, including unavailable revisions.",
	})
	if err != nil {
		return publication{}, err
	}
	extract, err := frame.NewTypedMethod[PDFRequest, PDFExtraction](frame.MethodConfig{
		Name: "flame.research-artifact/extract-pdf.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Read extraction and page coverage from an exact retained render of a Project PDF without starting a new render.",
	})
	if err != nil {
		return publication{}, err
	}
	capability, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.research-artifact.v1", Scope: extension.ScopeInstallation, Composition: plugincontract.Collection,
	}, read.Method(), extract.Method())
	if err != nil {
		return publication{}, err
	}
	return publication{capability: *capability, methods: Methods{Read: read, ExtractPDF: extract}}, nil
})
