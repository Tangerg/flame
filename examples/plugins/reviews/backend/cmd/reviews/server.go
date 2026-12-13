package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	reviews "github.com/Tangerg/flame/examples/plugins/reviews/backend/contract"

	runtimeclient "github.com/Tangerg/flame/sdk/go/client"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/frame/sdk/go/process"
	"github.com/Tangerg/scope/core/tool"
)

const (
	contribution = "review-operations"
	analyzers    = "analyzers"
)

const (
	listReviewsTool   = "list_reviews"
	updateReviewTool  = "update_review"
	analyzeReviewTool = "analyze_review"
)

const toolSummary = "Read, update and analyze the example reviews."

func newUnit(store *store) (backend.Unit, error) {
	if store == nil {
		return backend.Unit{}, fmt.Errorf("reviews: store is required")
	}
	contracts, err := reviews.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	analyzer, err := reviews.NewAnalyzerContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	slot := backend.RequirementSlot(contribution, analyzers)
	return backend.Unit{
		Name:          "reviews",
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Requirements:  map[string]*plugincontract.Capability{slot: analyzer.Capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			service := reviewService{store: store, contracts: contracts, runtime: setup.Runtime, analyzers: setup.Requirements[slot]}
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
				Receipts: func(ctx context.Context, request pluginsdk.ReceiptRequest) (pluginsdk.Receipt, error) {
					return store.receipt(ctx, request, contracts.Update.Method().Name())
				},
			}, nil
		},
	}, nil
}

type reviewService struct {
	store     *store
	contracts reviews.Contracts
	// runtime is nil when the package is isolated.
	runtime   *runtimeclient.Client
	analyzers []process.Import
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
		return reviews.Analysis{}, fmt.Errorf("reviews: expected the owned example review")
	}
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return reviews.Analysis{}, errors.New("reviews: the call has no invocation")
	}
	if s.runtime == nil {
		return reviews.Analysis{}, errors.New("reviews: analysis requires an installed Runtime connection")
	}
	return analyzeReview(ctx, s.runtime, s.analyzers, invocation.Target, current[0])
}

func (s reviewService) updateFromModel(ctx context.Context, _ reviews.Update) (reviews.UpdateResult, error) {
	id, err := pluginsdk.ToolCommandID(ctx)
	if err != nil {
		return reviews.UpdateResult{}, rejected("bounded invocation identity is required")
	}
	admitted, err := pluginsdk.ToolInput(ctx)
	if err != nil {
		return reviews.UpdateResult{}, err
	}
	result, err := s.store.update(ctx, id, admitted)
	if err != nil {
		return reviews.UpdateResult{}, err
	}
	if result.Type == reviews.Updated {
		return result, nil
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return reviews.UpdateResult{}, err
	}
	output := tool.NewTextOutput(string(encoded))
	output.Details = encoded
	failure, err := tool.NewFailure(tool.FailureConfig{Kind: tool.FailureKindFailed, Output: output, Cause: fmt.Errorf("reviews: %s", result.Type)})
	if err != nil {
		return reviews.UpdateResult{}, err
	}
	return reviews.UpdateResult{}, failure
}

func (s reviewService) modelTools() ([]tool.Tool, error) {
	list, err := tool.NewFunc(tool.FuncConfig{Name: listReviewsTool, Description: s.contracts.List.Method().Descriptor().Description}, func(ctx context.Context, _ struct{}) (reviews.ListResult, error) {
		return s.read(ctx)
	})
	if err != nil {
		return nil, err
	}
	update, err := tool.NewFunc(tool.FuncConfig{Name: updateReviewTool, Description: s.contracts.Update.Method().Descriptor().Description + " Runtime supplies the invocation identity; do not add a retry key to arguments."}, s.updateFromModel)
	if err != nil {
		return nil, err
	}
	analyze, err := tool.NewFunc(tool.FuncConfig{Name: analyzeReviewTool, Description: s.contracts.Analyzers.Method().Descriptor().Description}, func(ctx context.Context, _ struct{}) (reviews.Analysis, error) {
		return s.analyze(ctx)
	})
	if err != nil {
		return nil, err
	}
	return []tool.Tool{list, update, analyze}, nil
}

func (s reviewService) implementations() ([]frame.Implementation, error) {
	list, listErr := s.contracts.List.ImplementQuery(func(ctx context.Context, _ struct{}) (reviews.ListResult, error) {
		return s.read(ctx)
	})
	update, updateErr := s.contracts.Update.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ reviews.Update) (reviews.UpdateResult, error) {
		return s.store.update(ctx, invocation.CommandID(), invocation.Input())
	})
	analyze, analyzeErr := s.contracts.Analyzers.ImplementQuery(func(ctx context.Context, _ struct{}) (reviews.Analysis, error) {
		return s.analyze(ctx)
	})
	return []frame.Implementation{list, update, analyze}, errors.Join(listErr, updateErr, analyzeErr)
}

func rejected(message string) error {
	failure, err := tool.NewFailure(tool.FailureConfig{Kind: tool.FailureKindRejected, Output: tool.NewTextOutput(message)})
	if err != nil {
		return err
	}
	return failure
}
