package main

import (
	"context"
	"errors"
	"path/filepath"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chatclient"
)

const (
	providerContribution = "skills-provider"
	learningContribution = "skills-learning"
	archiveContribution  = "skills-archive"
)

func newUnit(data string) (backend.Unit, error) {
	provider, providerErr := skillprovider.Contract()
	afterRun, afterRunErr := runmaintenance.Contract()
	complete, completeErr := runmaintenance.CompleteMethod()
	discovery, discoveryErr := discoveryQuery()
	if err := errors.Join(providerErr, afterRunErr, completeErr, discoveryErr); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{
			providerContribution: provider, learningContribution: afterRun, archiveContribution: afterRun,
		},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			db, err := pluginstorage.Open(ctx, setup, filepath.Join(data, "skills.db"), reviewsSchema, openReviewsSchema, complexRunsSchema)
			if err != nil {
				return backend.Prepared{}, err
			}
			reviews, err := reviewMethods(db)
			if err != nil {
				return backend.Prepared{}, err
			}
			model, err := chatclient.New(pluginsdk.HostModel{Host: setup.Host})
			if err != nil {
				return backend.Prepared{}, err
			}
			library := skillprovider.Library{Host: setup.Host}
			learning := learner{db: db, setup: setup, library: library, model: model, reviews: setup.Source(providerContribution, provider)}
			learn, learnErr := complete.ImplementInvocation(learning.complete)
			archive, archiveErr := complete.ImplementInvocation(archivist{db: db, library: library}.complete)
			if err := errors.Join(learnErr, archiveErr); err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{
					providerContribution: append(reviews, discovery),
					learningContribution: {learn},
					archiveContribution:  {archive},
				},
				Receipts: pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}
