package main

import (
	"context"
	"path/filepath"

	rpc "github.com/Tangerg/flame/plugins/modelrouter/internal/contract"
	"github.com/Tangerg/flame/plugins/modelrouter/internal/routing"
	"github.com/Tangerg/flame/plugins/modelrouter/internal/wire"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	policyContribution    = "modelrouter-policy"
	selectionContribution = "modelrouter-selection"
)

var policies = pluginstorage.NewState("policy", routing.NewPolicy(), routing.Restore)

func newUnit(data string) (backend.Unit, error) {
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
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{policyContribution: contracts.Capability, selectionContribution: selectionContract},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			db, err := pluginstorage.Open(ctx, setup, filepath.Join(data, "modelrouter.db"), policies.Schema())
			if err != nil {
				return backend.Prepared{}, err
			}
			replace, err := pluginstorage.CommandImplementation(db, contracts.Replace, classify, func(ctx context.Context, input wire.ReplaceInput) (pluginstorage.CommandPlan[routing.Snapshot], error) {
				return policies.Update(ctx, db, func(policy routing.Policy) (routing.Policy, error) {
					return policy.Replace(input.ExpectedRevision, input.Rules)
				}, routing.Policy.Snapshot)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			get, err := contracts.Get.ImplementQuery(func(ctx context.Context, _ struct{}) (routing.Snapshot, error) {
				policy, err := policies.Read(ctx, db)
				return policy.Snapshot(), pluginsdk.Refuse(err, classify)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			selection, err := selectionMethod.ImplementQuery(func(ctx context.Context, request pluginsdk.ModelSelectionRequest) (pluginsdk.ModelSelection, error) {
				return selectModel(ctx, db, request)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{policyContribution: {replace, get}, selectionContribution: {selection}},
				Receipts:      pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}

func selectModel(ctx context.Context, db framesqlite.Database, request pluginsdk.ModelSelectionRequest) (pluginsdk.ModelSelection, error) {
	if err := request.Validate(); err != nil {
		return pluginsdk.ModelSelection{}, err
	}
	proposal := request.Proposed
	proposed, err := flamemodel.NewWithReasoningEffort(proposal.Provider, proposal.Model, proposal.ReasoningEffort)
	if err != nil {
		return pluginsdk.ModelSelection{}, err
	}
	policy, err := policies.Read(ctx, db)
	if err != nil {
		return pluginsdk.ModelSelection{}, err
	}
	selected, err := policy.Select(request.Use, proposed, &request.Request)
	if err != nil {
		return pluginsdk.ModelSelection{}, err
	}
	return pluginsdk.ModelSelection{Provider: selected.Provider(), Model: selected.Model(), ReasoningEffort: selected.ReasoningEffort()}, nil
}
