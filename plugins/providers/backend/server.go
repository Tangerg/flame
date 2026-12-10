package main

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/scope/core/chat"
)

func newUnit(store *store, deployments azureDeployments) (backend.Unit, error) {
	if store == nil || !store.db.Valid() {
		return backend.Unit{}, errors.New("model provider: private store is required")
	}
	contract, err := modelprovider.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	var errs []error
	profiles := lookupMethod(modelprovider.ProfilesMethod, &errs)
	remote := lookupMethod(modelprovider.RemoteModelsMethod, &errs)
	verify := lookupMethod(modelprovider.VerifyMethod, &errs)
	openChat := lookupMethod(modelprovider.OpenChatMethod, &errs)
	openEmbedding := lookupMethod(modelprovider.OpenEmbeddingMethod, &errs)
	reopen := lookupMethod(modelprovider.ReopenChatMethod, &errs)
	release := lookupMethod(modelprovider.CloseMethod, &errs)
	call := lookupMethod(modelprovider.CallMethod, &errs)
	count := lookupMethod(modelprovider.CountMethod, &errs)
	embed := lookupMethod(modelprovider.EmbedMethod, &errs)
	stream := lookupMethod(modelprovider.StreamMethod, &errs)
	if err := errors.Join(errs...); err != nil {
		return backend.Unit{}, err
	}
	found := discovery{deployments: deployments}
	originalChat := openChat.Method().Name()
	implement := func(implementation frame.Implementation, err error) frame.Implementation {
		errs = append(errs, err)
		return implementation
	}
	implementations := []frame.Implementation{
		implement(profiles.ImplementQuery(func(context.Context, struct{}) ([]modelprovider.Profile, error) {
			return providers.published(), nil
		})),
		implement(remote.ImplementQuery(found.remoteModels)),
		implement(verify.ImplementQuery(found.verify)),
		implement(openChat.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ modelprovider.Open) (modelprovider.Chat, error) {
			return openClient(ctx, store, chatClient, invocation, func(handle modelprovider.Handle, client *client, input modelprovider.Open) modelprovider.Chat {
				return chatProjection(handle, client, input, pluginsdk.CommandID(invocation.CommandID()))
			})
		})),
		implement(reopen.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ modelprovider.Reopen) (modelprovider.Chat, error) {
			return store.reopenChat(ctx, originalChat, invocation)
		})),
		implement(openEmbedding.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ modelprovider.Open) (modelprovider.Embedder, error) {
			return openClient(ctx, store, embeddingClient, invocation, func(handle modelprovider.Handle, _ *client, input modelprovider.Open) modelprovider.Embedder {
				return modelprovider.Embedder{Handle: handle, Provider: input.Connection.Provider, Model: input.Model, Space: embeddingSpaceID(input.Connection.Provider, input.Model, input.Connection.BaseURL)}
			})
		})),
		implement(release.ImplementInvocation(store.closeClient)),
		implement(call.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ modelprovider.ChatRequest) (modelprovider.ChatResult, error) {
			return execute(ctx, store, invocation, modelprovider.ChatRequest.Validate, store.call)
		})),
		implement(count.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ modelprovider.ChatRequest) (modelprovider.TokenCount, error) {
			return execute(ctx, store, invocation, modelprovider.ChatRequest.Validate, store.count)
		})),
		implement(embed.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ modelprovider.EmbeddingRequest) (modelprovider.EmbeddingResult, error) {
			return execute(ctx, store, invocation, func(input modelprovider.EmbeddingRequest) error { _, err := input.Native(); return err }, store.embed)
		})),
		implement(stream.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ modelprovider.ChatRequest, send frame.Send[chat.ResponseDelta]) (modelprovider.StreamReceipt, error) {
			return store.stream(ctx, invocation, send)
		})),
	}
	if err := errors.Join(errs...); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "providers",
		Contributions: map[string]*plugincontract.Capability{contribution: contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: implementations},
				Receipts:      pluginstorage.Receipts(store.db),
			}, nil
		},
	}, nil
}

const contribution = "model-provider"

func lookupMethod[M any](resolve func() (M, error), errs *[]error) M {
	method, err := resolve()
	if err != nil {
		*errs = append(*errs, err)
	}
	return method
}

type discovery struct{ deployments azureDeployments }

func (d discovery) remoteModels(ctx context.Context, connection modelprovider.Connection) ([]string, error) {
	spec, err := newClientSpec(connection)
	if err != nil {
		return nil, invalidConnection()
	}
	values, err := spec.listModels(ctx, d.deployments)
	if err != nil {
		return nil, &frame.Refusal{Code: string(failure(err).Kind), Message: "model provider: model discovery failed"}
	}
	return values, nil
}

func (d discovery) verify(ctx context.Context, connection modelprovider.Connection) (struct{}, error) {
	spec, err := newClientSpec(connection)
	if err != nil {
		return struct{}{}, invalidConnection()
	}
	if err := spec.verify(ctx); err != nil {
		return struct{}{}, &frame.Refusal{Code: string(failure(err).Kind), Message: "model provider: connection verification failed"}
	}
	return struct{}{}, nil
}

func invalidConnection() error {
	return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: "model provider: invalid connection"}
}
