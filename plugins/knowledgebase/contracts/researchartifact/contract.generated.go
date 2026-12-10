// Code generated from the Deliverables research artifact contract. DO NOT EDIT.
package researchartifact

import (
	_ "embed"

	frame "github.com/Tangerg/frame/sdk/go"

	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

//go:embed descriptor.generated.json
var descriptor string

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
	Read       frame.TypedMethod[Request, Evidence]
	ExtractPDF frame.TypedMethod[PDFRequest, PDFExtraction]
}

func Contract() (*plugincontract.Capability, Methods, error) {
	capability, err := plugincontract.ParseCapability([]byte(descriptor))
	if err != nil {
		return nil, Methods{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	result := Methods{
		Read:       plugincontract.Bind[Request, Evidence](methods, Read),
		ExtractPDF: plugincontract.Bind[PDFRequest, PDFExtraction](methods, ExtractPDF),
	}
	return capability, result, methods.Err()
}
