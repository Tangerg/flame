package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	reviews "github.com/Tangerg/flame/examples/plugins/reviews/backend/contract"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	frameprocess "github.com/Tangerg/frame/sdk/go/process"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

const (
	contribution = "review-operations"
	analyzers    = "analyzers"
)

const (
	listReviewsTool   = "reviews_list_reviews"
	updateReviewTool  = "reviews_update_review"
	analyzeReviewTool = "reviews_analyze_review"
)

const toolSummary = "Read, update and analyze the example reviews."

func newUnit(data string) (backend.Unit, error) {
	contracts, err := reviews.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	analyzer, err := reviews.NewAnalyzerContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	slot := process.RequirementSlot(contribution, analyzers)
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Requirements:  map[string]*plugincontract.Capability{slot: analyzer.Capability},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			store, err := openStore(ctx, setup, data)
			if err != nil {
				return backend.Prepared{}, err
			}
			service := reviewService{owner: protocol.ReleaseID{InstallationID: setup.Installation, Release: setup.Release}, store: store, contracts: contracts, runtime: setup.Runtime, analyzers: setup.Requirements[slot]}
			tools, err := service.modelTools()
			if err != nil {
				return backend.Prepared{}, err
			}
			implementations, err := service.implementations()
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: implementations},
				ToolSummary:   toolSummary,
				Tools:         tools,
				Receipts:      pluginstorage.Receipts(store.db),
			}, nil
		},
	}, nil
}

type reviewService struct {
	owner     protocol.ReleaseID
	store     *store
	contracts reviews.Contracts
	// runtime is nil when the package is isolated.
	runtime   *runtimeclient.Client
	analyzers []frameprocess.Import
}

func (s reviewService) read(ctx context.Context) (reviews.ListResult, error) {
	snapshots, err := s.store.list(ctx)
	return reviews.ListResult{Reviews: snapshots}, err
}

func (s reviewService) analyze(ctx context.Context) (reviews.Analysis, error) {
	current, err := s.store.list(ctx)
	if err != nil {
		return reviews.Analysis{}, err
	}
	if len(current) != 1 {
		return reviews.Analysis{}, errors.New("reviews: expected the owned example review")
	}
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return reviews.Analysis{}, errors.New("reviews: the call has no invocation")
	}
	if s.runtime == nil {
		return reviews.Analysis{}, errors.New("reviews: analysis requires an installed Runtime connection")
	}
	return analyzeReview(ctx, s.runtime, s.owner, s.analyzers, invocation.Target, current[0])
}

func updateFailure(result reviews.UpdateResult) error {
	if result.Type == reviews.Updated {
		return nil
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return err
	}
	output := toolcontract.NewTextOutput(string(encoded))
	output.Details = encoded
	failure, err := toolcontract.NewFailure(toolcontract.FailureConfig{Kind: toolcontract.FailureKindFailed, Output: output, Cause: fmt.Errorf("reviews: %s", result.Type)})
	if err != nil {
		return err
	}
	return failure
}

func (s reviewService) modelTools() ([]pluginsdk.Tool, error) {
	list, err := pluginsdk.NewQueryTool(pluginsdk.ToolConfig{Name: listReviewsTool, Title: "List reviews", Description: s.contracts.List.Method().Descriptor().Description}, func(ctx context.Context, _ struct{}) (reviews.ListResult, error) {
		return s.read(ctx)
	})
	if err != nil {
		return nil, err
	}
	method := s.contracts.Update.Method()
	update, err := pluginsdk.NewCommandTool(pluginsdk.ToolConfig{
		Name: updateReviewTool, Title: "Update a review", Description: method.Descriptor().Description,
	}, pluginsdk.ToolCommand[reviews.Update, reviews.UpdateResult]{
		Method:  method.Name(),
		Execute: s.store.update, Failure: updateFailure,
	})
	if err != nil {
		return nil, err
	}
	analyze, err := pluginsdk.NewQueryTool(pluginsdk.ToolConfig{Name: analyzeReviewTool, Title: "Analyze a review", Description: s.contracts.Analyzers.Method().Descriptor().Description}, func(ctx context.Context, _ struct{}) (reviews.Analysis, error) {
		return s.analyze(ctx)
	})
	if err != nil {
		return nil, err
	}
	return []pluginsdk.Tool{list, update, analyze}, nil
}

func (s reviewService) implementations() ([]frame.Implementation, error) {
	list, listErr := s.contracts.List.ImplementQuery(func(ctx context.Context, _ struct{}) (reviews.ListResult, error) {
		return s.read(ctx)
	})
	update, updateErr := s.contracts.Update.ImplementInvocation(s.store.update)
	analyze, analyzeErr := s.contracts.Analyzers.ImplementQuery(func(ctx context.Context, _ struct{}) (reviews.Analysis, error) {
		return s.analyze(ctx)
	})
	return []frame.Implementation{list, update, analyze}, errors.Join(listErr, updateErr, analyzeErr)
}
