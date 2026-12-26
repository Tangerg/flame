package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/scope/core/chat"

	frame "github.com/Tangerg/frame/sdk/go"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
)

const (
	probeTimeout                   = 4 * time.Second
	verificationExchangeTimeout    = 30 * time.Second
	maximumModelProbeResponseBytes = 1 << 20
	maximumRemoteModelCount        = 4096
)

type modelLister interface {
	ListModels(context.Context, int, int64) ([]string, error)
}

func (g gateway) remoteModels(ctx context.Context, connection modelprovider.Connection) ([]string, error) {
	profile, to, err := g.admit(connection, connection)
	if err != nil {
		return nil, err
	}
	ids, err := g.advertisedModels(ctx, profile, to)
	if err != nil {
		return nil, &frame.Refusal{Code: string(failure(err).Kind), Message: "model provider: model discovery failed"}
	}
	return ids, nil
}

func (g gateway) advertisedModels(ctx context.Context, profile providerProfile, to target) ([]string, error) {
	if profile.metadata.ID == string(providerAzureOpenAI) {
		return g.deployments.forEndpoint(to.BaseURL)
	}
	client, err := profile.chat(ctx, to)
	if err != nil {
		return nil, err
	}
	lister, offered := client.(modelLister)
	if !offered {
		return nil, fmt.Errorf("model provider: %s does not list its models", profile.metadata.ID)
	}
	return listModels(ctx, lister)
}

func (g gateway) verify(ctx context.Context, connection modelprovider.Connection) (struct{}, error) {
	profile, to, err := g.admit(connection, connection)
	if err != nil {
		return struct{}{}, err
	}
	if err := prove(ctx, profile, to); err != nil {
		return struct{}{}, &frame.Refusal{Code: string(failure(err).Kind), Message: "model provider: connection verification failed"}
	}
	return struct{}{}, nil
}

// A capped generation is refused by reasoning models whose minimum output exceeds
// the cap, so a model listing proves the connection where the client has one.
func prove(ctx context.Context, profile providerProfile, to target) error {
	client, err := profile.chat(ctx, to)
	if err != nil {
		return err
	}
	if lister, offered := client.(modelLister); offered {
		_, err = listModels(ctx, lister)
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, verificationExchangeTimeout)
	defer cancel()
	_, err = chat.Collect(exchange(ctx, client, &chat.Request{
		Messages: []chat.Message{chat.NewUserMessage(chat.NewTextPart("ping"))},
		Options:  chat.Options{Model: profile.metadata.DefaultModel},
	}))
	return err
}

func listModels(ctx context.Context, lister modelLister) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	ids, err := lister.ListModels(ctx, maximumRemoteModelCount, maximumModelProbeResponseBytes)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := flamemodel.NewModelIdentity(id); err != nil {
			return nil, fmt.Errorf("model provider: advertised model identity %q: %w", id, err)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}
