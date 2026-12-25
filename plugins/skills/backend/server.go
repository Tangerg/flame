package main

import (
	"context"
	"errors"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"
)

const contribution = "skill-learning"

func newUnit(learning *learner) (backend.Unit, error) {
	if learning == nil {
		return backend.Unit{}, errors.New("skill learning: learner is required")
	}
	contract, err := skilllearning.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	mine, err := skilllearning.MineMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	archive, err := skilllearning.ArchiveMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	reviews, reviewsErr := reviewMethods(learning.db)
	discovery, discoveryErr := discoveryQuery()
	archiving, archiveErr := archive.ImplementQuery(func(_ context.Context, request skilllearning.ArchiveRequest) (skilllearning.ArchiveAdvice, error) {
		if request.Now.IsZero() {
			return skilllearning.ArchiveAdvice{}, &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: "skill learning: archive time is required"}
		}
		return skilllearning.ArchiveAdvice{InactiveSince: new(request.Now.Add(-idleRetention))}, nil
	})
	if err := errors.Join(reviewsErr, discoveryErr, archiveErr); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "skills",
		Contributions: map[string]*plugincontract.Capability{contribution: contract},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			inputs := remoteInputs{host: setup.Host}
			mining, err := mine.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, request skilllearning.Run) (skilllearning.MineResult, error) {
				return learning.propose(ctx, invocation, request, inputs)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			implementations := append([]frame.Implementation{mining, archiving, discovery}, reviews...)
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: implementations},
				Receipts:      pluginstorage.Receipts(learning.db),
			}, nil
		},
	}, nil
}

func (l *learner) propose(ctx context.Context, invocation frame.Invocation, run skilllearning.Run, inputs remoteInputs) (skilllearning.MineResult, error) {
	if !inputs.host.Valid() {
		return skilllearning.MineResult{}, errors.New("skill learning: the Runtime host is required")
	}
	if err := run.Validate(); err != nil {
		return skilllearning.MineResult{}, &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: err.Error()}
	}
	return pluginstorage.InvokeAfter(ctx, l.db, invocation, nil, func(ctx context.Context) (*skilllearning.Proposal, error) {
		proposal, err := l.mine(ctx, run, inputs)
		if err != nil {
			// The attempt has used up the turn of its session, so its failure is retained.
			return nil, pluginsdk.Failed(err)
		}
		return proposal, nil
	}, func(ctx context.Context, proposal *skilllearning.Proposal) (pluginstorage.CommandPlan[skilllearning.MineResult], error) {
		return l.planMined(ctx, invocation.CommandID(), run, proposal)
	})
}

func (l *learner) planMined(ctx context.Context, command string, run skilllearning.Run, proposal *skilllearning.Proposal) (pluginstorage.CommandPlan[skilllearning.MineResult], error) {
	if proposal == nil {
		return pluginstorage.NewCommandPlan(skilllearning.MineResult{}, nil)
	}
	review := skilllearning.ReviewRef{Command: command}
	open, err := (reviewStore{db: l.db}).prepareOpen(ctx, review, proposal.Draft(run))
	if err != nil {
		return pluginstorage.CommandPlan[skilllearning.MineResult]{}, err
	}
	return pluginstorage.NewCommandPlan(skilllearning.MineResult{Opened: &skilllearning.Mined{Review: review, Revises: proposal.Previous != ""}}, open)
}
