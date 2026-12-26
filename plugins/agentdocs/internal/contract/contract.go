// Package contract describes the documents that the plugin finds.
package contract

//go:generate sh -c "go run ./cmd/descriptor | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"
//go:generate sh -c "go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk contract run-context > ../../package/io.github.tangerg.flame/contracts/context.generated.json"

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type ListRequest struct {
	CWD string `json:"cwd"`
}

// Documents are listed in the order in which the model reads them.
type Documents struct {
	Documents []Document `json:"documents"`
	Bytes     int64      `json:"bytes"`
	Limit     int64      `json:"limit"`
}

type Document struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

var list = plugincontract.DeclareMethod(frame.NewTypedMethod[ListRequest, Documents], frame.MethodConfig{
	Name: "flame.agentdocs/list.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
	Description: "List the AGENTS.md documents that apply in a directory.",
})

func ListMethod() (frame.TypedMethod[ListRequest, Documents], error) { return list() }

var capability = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{
	Reference: "flame.agentdocs.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
}, list)

func Capability() (*plugincontract.Capability, error) { return capability() }
