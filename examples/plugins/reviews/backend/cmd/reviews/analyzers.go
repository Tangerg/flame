package main

import (
	"context"
	"fmt"
	"slices"

	reviews "github.com/Tangerg/flame/examples/plugins/reviews/backend/contract"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	frameprocess "github.com/Tangerg/frame/sdk/go/process"
)

// Runtime resolves which analyzers apply to the review; the backend reaches each
// through the import Runtime planned for that same contribution.
func analyzeReview(ctx context.Context, resolver runtimeclient.PointResolver, owner protocol.ReleaseID, importedAnalyzers []frameprocess.Import, target framecall.Target, review reviews.Snapshot) (reviews.Analysis, error) {
	contract, err := reviews.NewAnalyzerPoint()
	if err != nil {
		return reviews.Analysis{}, err
	}
	values, err := runtimeclient.ResolvePointValues[reviews.Analyzer](ctx, resolver, owner, reviews.AnalyzerPoint, contract, target, map[string]any{"reviewStatus": review.Status}, nil)
	if err != nil {
		return reviews.Analysis{}, err
	}
	contracts, err := reviews.NewAnalyzerContracts()
	if err != nil {
		return reviews.Analysis{}, err
	}
	findings := make([]reviews.Finding, 0)
	for _, value := range values {
		planned := slices.IndexFunc(importedAnalyzers, func(imported frameprocess.Import) bool {
			return string(imported.Source.InstallationID) == value.Source.InstallationID && imported.Source.Release.String() == value.Source.Release && imported.Source.Export == value.Value.Contribution
		})
		if planned < 0 {
			return reviews.Analysis{}, fmt.Errorf("reviews: analyzer %s is not planned for this backend", value.Value.Title)
		}
		result, err := contracts.Analyze.Query(ctx, importedAnalyzers[planned].Service, review)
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
