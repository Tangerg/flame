package main

//go:generate sh -c "go run . > ../../descriptor.generated.json"
//go:generate cp ../../descriptor.generated.json ../../../deliverables/contracts/research-artifact.json
//go:generate cp ../../descriptor.generated.json ../../../knowledgebase/package/io.github.tangerg.flame/contracts/research-artifact.generated.json
//go:generate sh -c "mkdir -p ../../../knowledgebase/contracts/researchartifact && (printf '%s\n' '// Code generated from the research artifact contract. DO NOT EDIT.'; cat ../../contract.go) > ../../../knowledgebase/contracts/researchartifact/contract.generated.go"
//go:generate cp ../../descriptor.generated.json ../../../knowledgebase/contracts/researchartifact/descriptor.generated.json

import (
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/plugins/researchartifact"
	"github.com/Tangerg/frame"
)

func main() { plugincontract.Publish(define) }

func define() (*plugincontract.Capability, error) {
	read, err := pluginmcp.NewMethod[researchartifact.Request, researchartifact.Evidence](frame.MethodConfig{
		Name: researchartifact.Read, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Check Project access, exact native revision and optional chart identity at the original revision and current head.",
	})
	if err != nil {
		return nil, err
	}
	extract, err := pluginmcp.NewMethod[researchartifact.PDFRequest, researchartifact.PDFExtraction](frame.MethodConfig{
		Name: researchartifact.ExtractPDF, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Read extraction and page coverage from an exact retained render of a Project PDF without starting a new render.",
	})
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: researchartifact.Reference, Scope: extension.ScopeInstallation, Composition: plugincontract.Collection,
	}, read.Descriptor(), extract.Descriptor())
}
