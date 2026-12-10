package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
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
	discovery, discoveryErr := discoveryMethods(learning.db)
	archiving, archiveErr := archive.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ skilllearning.ArchiveRequest) (skilllearning.ArchiveAdvice, error) {
		return learningCommand(ctx, learning, invocation, func(request skilllearning.ArchiveRequest) error {
			if request.Now.IsZero() {
				return errors.New("skill learning: archive time is required")
			}
			return nil
		}, func(_ context.Context, request skilllearning.ArchiveRequest) (skilllearning.ArchiveAdvice, error) {
			return learning.archive(request.Now), nil
		}, nil)
	})
	if err := errors.Join(reviewsErr, discoveryErr, archiveErr); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "skills",
		Contributions: map[string]*plugincontract.Capability{contribution: contract},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			inputs := remoteInputs{host: setup.Host}
			mining, err := mine.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ skilllearning.Run) (skilllearning.MineResult, error) {
				if inputs.host == nil {
					return skilllearning.MineResult{}, errors.New("skill learning: the Runtime host is required")
				}
				return learningCommand(ctx, learning, invocation, skilllearning.Run.Validate, func(ctx context.Context, run skilllearning.Run) (skilllearning.MineResult, error) {
					result, err := learning.mine(ctx, run, inputs)
					if err != nil || result.Proposal == nil {
						return result, err
					}
					allowed, err := inputs.admitMined(ctx, *result.Proposal)
					if err != nil || !allowed {
						return skilllearning.MineResult{}, err
					}
					return result, nil
				}, func(ctx context.Context, run skilllearning.Run, result skilllearning.MineResult) (func(context.Context) error, error) {
					return learning.prepareMined(ctx, invocation.CommandID(), run, result)
				})
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			implementations := append(append([]frame.Implementation{mining, archiving}, reviews...), discovery...)
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: implementations},
				Receipts:      pluginstorage.Receipts(learning.db),
			}, nil
		},
	}, nil
}

func learningCommand[P, R any](ctx context.Context, l *learner, invocation frame.Invocation, validate func(P) error, execute func(context.Context, P) (R, error), prepareRecord func(context.Context, P, R) (func(context.Context) error, error)) (R, error) {
	var zero R
	input := invocation.Input()
	var request P
	prepared, reply, err := pluginstorage.AdmitCommand(ctx, l.db, invocation.Member(), invocation.CommandID(), input, func(context.Context) error {
		if err := json.Unmarshal(input.Bytes(), &request, json.RejectUnknownMembers(true)); err != nil {
			return err
		}
		if err := validate(request); err != nil {
			return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: err.Error()}
		}
		return nil
	})
	if err != nil {
		return zero, err
	}
	if len(reply) != 0 {
		return pluginsdk.DecodeReply[R](reply)
	}
	if !prepared.NewlyAdmitted() {
		return zero, pluginstorage.ErrCommandUnconfirmed
	}
	value, err := execute(ctx, request)
	if errors.Is(err, errInvalidSkillDraft) {
		refusal := &frame.Refusal{Code: refusalInvalidSkillDraft, Message: errInvalidSkillDraft.Error()}
		return pluginstorage.CompleteExternalCommand(ctx, prepared, nil, func(context.Context) (pluginstorage.CommandPlan[R], error) {
			return pluginstorage.CommandPlan[R]{}, refusal
		})
	}
	if err != nil {
		return zero, err
	}
	return pluginstorage.CompleteExternalCommand(ctx, prepared, nil, func(ctx context.Context) (pluginstorage.CommandPlan[R], error) {
		var persist func(context.Context) error
		if prepareRecord != nil {
			var err error
			persist, err = prepareRecord(ctx, request, value)
			if err != nil {
				return pluginstorage.CommandPlan[R]{}, err
			}
		}
		return pluginstorage.NewCommandPlan(value, persist)
	})
}

func (l *learner) prepareMined(ctx context.Context, id string, run skilllearning.Run, result skilllearning.MineResult) (func(context.Context) error, error) {
	if result.Proposal == nil {
		return nil, nil
	}
	return (reviewQueue{db: l.db}).prepareStage(ctx, id, result.Proposal.Draft(run))
}
