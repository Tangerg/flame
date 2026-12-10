package main

import (
	"context"

	reviews "github.com/Tangerg/flame/examples/plugins/reviews/backend/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

const contribution = "analyzer"

func main() { backend.Main("review analyzer", run) }

func run(ctx context.Context, _ string) error {
	contracts, err := reviews.NewAnalyzerContracts()
	if err != nil {
		return err
	}
	analyzer, err := contracts.Analyze.ImplementQuery(func(_ context.Context, snapshot reviews.Snapshot) (reviews.Findings, error) {
		return analyze(snapshot)
	})
	if err != nil {
		return err
	}
	return backend.Serve(ctx, backend.Unit{
		Name:          "analyzer",
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{contribution: {analyzer}}}, nil
		},
	})
}

func analyze(snapshot reviews.Snapshot) (reviews.Findings, error) {
	if err := snapshot.Validate(); err != nil {
		return reviews.Findings{}, err
	}
	findings := make([]reviews.Finding, 0, 1)
	if snapshot.Status == reviews.Open {
		findings = append(findings, reviews.Finding{Code: "unresolvedReview", Message: "The inspected review remains open; verify its evidence before resolving it.", ReviewID: snapshot.ID, Revision: snapshot.Revision})
	}
	return reviews.Findings{Findings: findings}, nil
}
