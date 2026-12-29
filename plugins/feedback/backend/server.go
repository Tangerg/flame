package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/plugins/feedback/backend/observation"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func prepareFeedback(in extension.FeedbackDraft) (framevalue.JSON, error) {
	var draft observation.Draft
	if err := in.Payload.Decode(&draft); err != nil {
		return framevalue.JSON{}, observation.ErrInvalid.Wrap(err)
	}
	if err := draft.Validate(); err != nil {
		return framevalue.JSON{}, err
	}
	return in.Payload, nil
}

func newUnit(data string) (backend.Unit, error) {
	contract, err := pluginsdk.FeedbackContract()
	if err != nil {
		return backend.Unit{}, err
	}
	prepareMethod, err := pluginsdk.PrepareFeedbackMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	classify := func(err error) (string, bool) { return "invalid_feedback", errors.Is(err, observation.ErrInvalid) }
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{"feedback": contract},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			db, err := pluginstorage.Open(ctx, setup, filepath.Join(data, "commands.db"))
			if err != nil {
				return backend.Prepared{}, err
			}
			prepare, err := pluginstorage.CommandImplementation(db, prepareMethod, classify, func(_ context.Context, in extension.FeedbackDraft) (pluginstorage.CommandPlan[framevalue.JSON], error) {
				signal, err := prepareFeedback(in)
				if err != nil {
					return pluginstorage.CommandPlan[framevalue.JSON]{}, err
				}
				return pluginstorage.NewCommandPlan(signal, nil)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{Contributions: map[string][]frame.Implementation{"feedback": {prepare}}, Receipts: pluginstorage.Receipts(db)}, nil
		},
	}, nil
}
