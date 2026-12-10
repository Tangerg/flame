package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/feedback/backend/observation"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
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

func newUnit(db framesqlite.Database) (backend.Unit, error) {
	contract, err := plugin.FeedbackContract()
	if err != nil {
		return backend.Unit{}, err
	}
	prepareMethod, err := plugin.PrepareFeedbackMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	classify := func(err error) (string, bool) { return "invalid_feedback", errors.Is(err, observation.ErrInvalid) }
	prepare, err := pluginstorage.CommandImplementation(db, prepareMethod, classify, func(_ context.Context, in extension.FeedbackDraft) (pluginstorage.CommandPlan[framevalue.JSON], error) {
		signal, err := prepareFeedback(in)
		if err != nil {
			return pluginstorage.CommandPlan[framevalue.JSON]{}, err
		}
		return pluginstorage.NewCommandPlan(signal, nil)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "feedback",
		Contributions: map[string]*plugincontract.Capability{"feedback": contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{"feedback": {prepare}}, Receipts: pluginstorage.Receipts(db)}, nil
		},
	}, nil
}
