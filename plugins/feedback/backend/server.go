package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	"github.com/Tangerg/flame/plugins/feedback/backend/observation"

	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func prepareFeedback(in extension.FeedbackDraft) (framevalue.JSON, error) {
	var draft observation.Draft
	if err := in.Payload.Decode(&draft); err != nil {
		return framevalue.JSON{}, errors.Join(observation.ErrInvalid, err)
	}
	if err := draft.Validate(); err != nil {
		return framevalue.JSON{}, err
	}
	return in.Payload, nil
}

func newServer(db framesqlite.Database) (*sdk.Server, error) {
	contract, err := plugin.FeedbackContract()
	if err != nil {
		return nil, err
	}
	prepareMethod, err := plugin.PrepareFeedbackMethod()
	if err != nil {
		return nil, err
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.feedback", Version: "2.0.0"}, nil)
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return nil, err
	}
	classify := func(err error) (string, bool) { return "invalid_feedback", errors.Is(err, observation.ErrInvalid) }
	if err := errors.Join(pluginstorage.RegisterReceipts(backend, db), pluginstorage.RegisterCommand(backend, db, prepareMethod, classify, func(_ context.Context, _ *sdk.ServerSession, in extension.FeedbackDraft) (pluginstorage.CommandPlan[framevalue.JSON], error) {
		signal, err := prepareFeedback(in)
		if err != nil {
			return pluginstorage.CommandPlan[framevalue.JSON]{}, err
		}
		return pluginstorage.NewCommandPlan(signal, nil)
	})); err != nil {
		return nil, err
	}
	if err := backend.BindCapability("feedback", contract); err != nil {
		return nil, err
	}
	if err := backend.Publish(); err != nil {
		return nil, err
	}
	return server, nil
}
