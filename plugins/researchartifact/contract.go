package researchartifact

//go:generate sh -c "go run ./cmd/descriptor > ../deliverables/contracts/research-artifact.json"
//go:generate sh -c "go run ./cmd/descriptor > ../knowledgebase/package/io.github.tangerg.flame/contracts/research-artifact.generated.json"

import (
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/frame"
)

const Reference = "flame.research-artifact.v1"
const Read = "flame.research-artifact/read.v1"
const ExtractPDF = "flame.research-artifact/extract-pdf.v1"

type Request struct {
	Project  string `json:"project" jsonschema:"minLength=1,maxLength=256"`
	ID       string `json:"id" jsonschema:"pattern=^[a-f0-9]{64}$"`
	Revision string `json:"revision" jsonschema:"pattern=^[a-f0-9]{64}$"`
	Object   string `json:"object,omitempty" jsonschema:"maxLength=2048"`
}

type Evidence struct {
	Available      bool   `json:"available"`
	Title          string `json:"title,omitempty"`
	Format         string `json:"format,omitempty"`
	AcceptedSHA256 string `json:"acceptedSha256,omitempty"`
	Head           string `json:"head,omitempty"`
	HeadSHA256     string `json:"headSha256,omitempty"`
	ObjectAtHead   bool   `json:"objectAtHead"`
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
	Read       *pluginmcp.Method[Request, Evidence]
	ExtractPDF *pluginmcp.Method[PDFRequest, PDFExtraction]
}

func Contract() (*plugincontract.Capability, Methods, error) {
	read, err := pluginmcp.NewMethod[Request, Evidence](frame.MethodConfig{
		Name: Read, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Check Project access, exact native revision and optional chart identity at the original revision and current head.",
	})
	if err != nil {
		return nil, Methods{}, err
	}
	extract, err := pluginmcp.NewMethod[PDFRequest, PDFExtraction](frame.MethodConfig{
		Name: ExtractPDF, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Read extraction and page coverage from an exact retained render of a Project PDF without starting a new render.",
	})
	if err != nil {
		return nil, Methods{}, err
	}
	capability, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: Reference, Scope: extension.ScopeInstallation, Composition: plugincontract.Collection,
	}, read.Descriptor(), extract.Descriptor())
	return capability, Methods{Read: read, ExtractPDF: extract}, err
}
