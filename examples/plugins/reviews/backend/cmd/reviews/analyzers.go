package main

import (
	"context"
	"fmt"
	"slices"

	reviews "github.com/Tangerg/flame/examples/plugins/reviews/backend/contract"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/frame/sdk/go/process"
)

// Runtime resolves which analyzers apply to the review; the backend reaches each
// through the import Runtime planned for that same contribution.
func analyzeReview(ctx context.Context, resolver runtimeclient.PointResolver, analyzers []process.Import, target framecall.Target, review reviews.Snapshot) (reviews.Analysis, error) {
	contract, err := reviews.NewAnalyzerPoint()
	if err != nil {
		return reviews.Analysis{}, err
	}
	values, err := runtimeclient.ResolvePointValues[reviews.Analyzer](ctx, resolver, contract, target, map[string]any{"reviewStatus": review.Status}, nil, protocol.CallOptions{})
	if err != nil {
		return reviews.Analysis{}, err
	}
	contracts, err := reviews.NewAnalyzerContracts()
	if err != nil {
		return reviews.Analysis{}, err
	}
	findings := make([]reviews.Finding, 0)
	for _, value := range values {
		planned := slices.IndexFunc(analyzers, func(imported process.Import) bool {
			return string(imported.Source.InstallationID) == value.InstallationID && imported.Source.Export == value.Value.Contribution
		})
		if planned < 0 {
			return reviews.Analysis{}, fmt.Errorf("reviews: analyzer %s is not planned for this backend", value.Value.Title)
		}
		result, err := contracts.Analyze.Query(ctx, analyzers[planned].Service, review)
		if err != nil {
			return reviews.Analysis{}, fmt.Errorf("reviews: analyzer %s: %w", value.Value.Title, err)
		}
		for _, finding := range result.Findings {
			if err := finding.Validate(review); err != nil {
				return reviews.Analysis{}, err
			}
		}
		findings = append(findings, result.Findings...)
	}
	return reviews.Analysis{Review: review, Findings: findings}, nil
}
