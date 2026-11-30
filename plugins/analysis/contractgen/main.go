package main

//go:generate sh -c "go run . | go run github.com/Tangerg/flame/packages/go-sdk/cmd/flame-sdk feature --feature - --out ../package/io.github.tangerg.flame/contracts --ts ../package/io.github.tangerg.flame/contracts --go-out ../contracts/contract.generated.go --go-package contracts"
//go:generate cp ../package/io.github.tangerg.flame/contracts/capability.generated.json ../../deliverables/package/io.github.tangerg.flame/sales-analysis/analysis.generated.json
//go:generate cp ../package/io.github.tangerg.flame/contracts/methods.generated.ts ../../deliverables/contracts/analysis.generated.ts

import (
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/plugins/analysis/internal/wire"
	"github.com/Tangerg/frame"
)

func main() {
	plugincontract.Publish(publish)
}

func method[I, O any](name string, kind frame.MethodKind, description string) (*pluginmcp.Method[I, O], error) {
	return pluginmcp.NewMethod[I, O](frame.MethodConfig{
		Name: name, Kind: kind, Target: extension.ScopeInstallation, Description: description,
	})
}

func publish() (*plugincontract.Capability, error) {
	ingest, e1 := method[wire.ImportInput, wire.Dataset](wire.ImportSales, frame.Command, "Store an exact sales CSV revision and report invalid data rows.")
	list, e2 := method[wire.ProjectInput, []wire.Dataset](wire.ListSales, frame.Query, "List the current sales datasets in a Project.")
	read, e3 := method[wire.ExactDataset, wire.Source](wire.ReadSales, frame.Query, "Read the original CSV and quality findings of an exact sales dataset revision.")
	run, e4 := method[wire.RunInput, wire.Result](wire.RunSales, frame.Command, "Calculate and retain monthly sales from an exact dataset revision and cost scenario.")
	results, e5 := method[wire.DatasetRef, []wire.ResultRef](wire.ListResults, frame.Query, "List up to 24 recent calculations for a Project sales dataset.")
	result, e6 := method[wire.ResultInput, wire.ResultView](wire.ReadResult, frame.Query, "Read one immutable sales result and check whether its calculation and source are current.")
	if err := errors.Join(e1, e2, e3, e4, e5, e6); err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.analysis.v1", Scope: extension.ScopeInstallation, Composition: plugincontract.Collection,
	}, ingest.Descriptor(), list.Descriptor(), read.Descriptor(), run.Descriptor(), results.Descriptor(), result.Descriptor())
}
