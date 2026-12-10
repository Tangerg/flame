package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/guardrails/internal/contract"
	"github.com/Tangerg/flame/plugins/guardrails/internal/guardrail"
	"github.com/Tangerg/flame/plugins/guardrails/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/scope/core/chat"

	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	policyContribution = "guardrails-policy"
	inputContribution  = "guardrails-input"
)

func newUnit(store *store) (backend.Unit, error) {
	if store == nil || !store.db.Valid() {
		return backend.Unit{}, errors.New("guardrails: private store is required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	inputMethod, err := pluginsdk.ModelInputMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	inputContract, err := pluginsdk.ModelInputContract()
	if err != nil {
		return backend.Unit{}, err
	}
	replace, err := pluginstorage.CommandImplementation(store.db, contracts.Replace, classify, func(ctx context.Context, input wire.ReplaceInput) (pluginstorage.CommandPlan[guardrail.Summary], error) {
		return store.prepareReplacement(ctx, input.ExpectedRevision, input.Phrases)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	get, err := contracts.Get.ImplementQuery(func(ctx context.Context, _ struct{}) (guardrail.Summary, error) {
		policy, err := store.read(ctx)
		return policy.Summary(), pluginsdk.Refuse(err, classify)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	input, err := inputMethod.ImplementQuery(func(ctx context.Context, request pluginsdk.ModelInputRequest) (chat.Request, error) {
		projected, err := guard(ctx, store, request)
		return projected, pluginsdk.Refuse(err, classify)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "guardrails",
		Contributions: map[string]*plugincontract.Capability{policyContribution: contracts.Capability, inputContribution: inputContract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{policyContribution: {replace, get}, inputContribution: {input}},
				Receipts:      pluginstorage.Receipts(store.db),
			}, nil
		},
	}, nil
}

func guard(ctx context.Context, store *store, request pluginsdk.ModelInputRequest) (chat.Request, error) {
	if err := request.Validate(); err != nil {
		return chat.Request{}, err
	}
	policy, err := store.read(ctx)
	if err != nil {
		return chat.Request{}, err
	}
	if err := inspectRequest(ctx, policy, &request.Request); err != nil {
		return chat.Request{}, err
	}
	return *request.Request.Clone(), nil
}
