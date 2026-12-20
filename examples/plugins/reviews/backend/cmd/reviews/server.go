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
	"github.com/Tangerg/flame/sdk/go/protocol"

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
				Receipts: func(ctx context.Context, request pluginsdk.ReceiptRequest) (pluginsdk.Receipt, error) {
					return store.receipt(ctx, request, contracts.Update.Method().Name())
				},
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
	return analyzeReview(ctx, s.runtime, s.owner, s.analyzers, invocation.Target, current[0])
}

func modelUpdate(result reviews.UpdateResult, err error) (reviews.UpdateResult, error) {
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
	list, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: listReviewsTool, Title: "List reviews", Description: s.contracts.List.Method().Descriptor().Description}, func(ctx context.Context, _ struct{}) (reviews.ListResult, error) {
		return s.read(ctx)
	})
	if err != nil {
		return nil, err
	}
	method := s.contracts.Update.Method()
	update, err := pluginsdk.NewCommandTool(pluginsdk.ToolConfig{
		Name: updateReviewTool, Title: "Update a review", Description: method.Descriptor().Description,
	}, pluginsdk.ToolCommand[reviews.Update, reviews.UpdateResult]{
		Method: method.Name(),
		Execute: func(ctx context.Context, command frame.Invocation, input reviews.Update) (reviews.UpdateResult, error) {
			return modelUpdate(s.store.update(ctx, command.CommandID(), command.Input(), input))
		},
		DecodeReply: func(reply []byte) (reviews.UpdateResult, error) {
			return modelUpdate(pluginsdk.DecodeReply[reviews.UpdateResult](reply))
		},
	})
	if err != nil {
		return nil, err
	}
	analyze, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: analyzeReviewTool, Title: "Analyze a review", Description: s.contracts.Analyzers.Method().Descriptor().Description}, func(ctx context.Context, _ struct{}) (reviews.Analysis, error) {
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
	update, updateErr := s.contracts.Update.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input reviews.Update) (reviews.UpdateResult, error) {
		return s.store.update(ctx, invocation.CommandID(), invocation.Input(), input)
	})
	analyze, analyzeErr := s.contracts.Analyzers.ImplementQuery(func(ctx context.Context, _ struct{}) (reviews.Analysis, error) {
		return s.analyze(ctx)
	})
	return []frame.Implementation{list, update, analyze}, errors.Join(listErr, updateErr, analyzeErr)
}
