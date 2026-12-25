package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/modelrouter/internal/contract"
	"github.com/Tangerg/flame/plugins/modelrouter/internal/routing"
	"github.com/Tangerg/flame/plugins/modelrouter/internal/wire"
	"github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	policyContribution    = "modelrouter-policy"
	selectionContribution = "modelrouter-selection"
)

func newUnit(store *store) (backend.Unit, error) {
	if store == nil || !store.db.Valid() {
		return backend.Unit{}, errors.New("model router: private store is required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	selectionMethod, err := pluginsdk.ModelSelectionMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	selectionContract, err := pluginsdk.ModelSelectionContract()
	if err != nil {
		return backend.Unit{}, err
	}
	replace, err := pluginstorage.CommandImplementation(store.db, contracts.Replace, classify, func(ctx context.Context, input wire.ReplaceInput) (pluginstorage.CommandPlan[routing.Snapshot], error) {
		return store.prepareReplacement(ctx, input.ExpectedRevision, input.Rules)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	get, err := contracts.Get.ImplementQuery(func(ctx context.Context, _ struct{}) (routing.Snapshot, error) {
		policy, err := store.read(ctx)
		return policy.Snapshot(), pluginsdk.Refuse(err, classify)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	selection, err := selectionMethod.ImplementQuery(func(ctx context.Context, request pluginsdk.ModelSelectionRequest) (pluginsdk.ModelSelection, error) {
		return selectModel(ctx, store, request)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "modelrouter",
		Contributions: map[string]*plugincontract.Capability{policyContribution: contracts.Capability, selectionContribution: selectionContract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{policyContribution: {replace, get}, selectionContribution: {selection}},
				Receipts:      pluginstorage.Receipts(store.db),
			}, nil
		},
	}, nil
}

func selectModel(ctx context.Context, store *store, request pluginsdk.ModelSelectionRequest) (pluginsdk.ModelSelection, error) {
	if err := request.Validate(); err != nil {
		return pluginsdk.ModelSelection{}, err
	}
	proposal := request.Proposed
	proposed, err := model.NewWithReasoningEffort(proposal.Provider, proposal.Model, proposal.ReasoningEffort)
	if err != nil {
		return pluginsdk.ModelSelection{}, err
	}
	policy, err := store.read(ctx)
	if err != nil {
		return pluginsdk.ModelSelection{}, err
	}
	selected, err := policy.Select(request.Use, proposed, &request.Request)
	if err != nil {
		return pluginsdk.ModelSelection{}, err
	}
	return pluginsdk.ModelSelection{Provider: selected.Provider(), Model: selected.Model(), ReasoningEffort: selected.ReasoningEffort()}, nil
}
