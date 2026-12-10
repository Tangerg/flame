package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"time"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	frame "github.com/Tangerg/frame/sdk/go"

	skillspec "github.com/Tangerg/scope/skills"
	"github.com/samber/lo"
)

type learningSkillSource interface {
	CurrentDocument(context.Context, string) (*skillspec.Skill, string, error)
}

type learningArchives interface {
	ArchiveIdle(context.Context, time.Time, time.Time) ([]string, error)
}

type SkillLearningConfig struct {
	Commands  *CommandCalls
	Utility   modeladapter.AuxiliaryResolver
	Source    learningSkillSource
	Proposals *SkillGovernance
	Archives  learningArchives
}

type SkillLearning struct {
	contract  *plugincontract.Capability
	commands  *CommandCalls
	utility   modeladapter.AuxiliaryResolver
	source    learningSkillSource
	proposals *SkillGovernance
	archives  learningArchives
}

func NewSkillLearning(config SkillLearningConfig) (*SkillLearning, error) {
	for _, dependency := range []struct {
		name  string
		value any
	}{
		{"commands", config.Commands}, {"utility resolver", config.Utility},
		{"skill source", config.Source}, {"proposals", config.Proposals}, {"archives", config.Archives},
	} {
		if lo.IsNil(dependency.value) {
			return nil, fmt.Errorf("skill learning: %s is required", dependency.name)
		}
	}
	contract, err := skilllearning.Contract()
	if err != nil {
		return nil, err
	}
	return &SkillLearning{contract: contract, commands: config.Commands, utility: config.Utility, source: config.Source, proposals: config.Proposals, archives: config.Archives}, nil
}

func (s *SkillLearning) maintain(ctx context.Context, binding plugins.ContributionBinding, plan runs.MaintenancePlan, work run.CompletedWork) error {
	mineErr := s.mine(ctx, binding, plan, work.ToolCalls)
	archiveErr := s.archive(ctx, binding, plan, work.FinishedAt)
	return errors.Join(mineErr, archiveErr)
}

func (s *SkillLearning) mine(ctx context.Context, binding plugins.ContributionBinding, plan runs.MaintenancePlan, completedToolCalls int64) error {
	if plan.Workspace == "" {
		return nil
	}
	method, err := skilllearning.MineMethod()
	if err != nil {
		return err
	}
	mining := maintenanceInvocation(ctx, method.Method().Name(), plan, binding)
	binding, err = s.miningBinding(ctx, mining, binding)
	if err != nil {
		return err
	}
	library, err := s.proposals.libraryID(ctx, plan.Workspace, skills.ScopeUser, binding)
	if err != nil {
		return err
	}
	request := skilllearning.Run{SessionID: plan.SessionID.String(), ToolCalls: completedToolCalls, Library: library}
	if err := request.Validate(); err != nil {
		return err
	}
	state := &learningAdmission{models: newExternalCallLedger("skill learning", skilllearning.MaxModelCalls)}
	services, err := s.services(plan, state)
	if err != nil {
		return err
	}
	reply, err := invokeResolvedCommand[skilllearning.Run, skilllearning.MineResult](mining, s.commands, method.Method().Name(), request, nil, func(context.Context) (plugins.ContributionBinding, error) { return binding, nil }, services...)
	_, callbackErr := state.outcome()
	if err := errors.Join(err, callbackErr); err != nil {
		return fmt.Errorf("skill learning: mine: %w", err)
	}
	advice := reply.value.Proposal
	if advice == nil {
		return nil
	}
	s.proposals.changed()
	recordMinedSkillProposal(ctx, advice.Revises)
	return nil
}

func (s *SkillLearning) miningBinding(ctx, mining context.Context, selected plugins.ContributionBinding) (plugins.ContributionBinding, error) {
	record, err := s.commands.routing.Get(mining, operation.Identity(mining))
	if errors.Is(err, plugin.ErrNotFound) || errors.Is(err, plugin.ErrCommandUnconfirmed) {
		return selected, nil
	}
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	return s.commands.original(ctx, record.Snapshot())
}

func (s *SkillLearning) archive(ctx context.Context, binding plugins.ContributionBinding, plan runs.MaintenancePlan, now time.Time) error {
	method, err := skilllearning.ArchiveMethod()
	if err != nil {
		return err
	}
	reply, err := invokeResolvedCommand[skilllearning.ArchiveRequest, skilllearning.ArchiveAdvice](maintenanceInvocation(ctx, method.Method().Name(), plan, binding), s.commands, method.Method().Name(), skilllearning.ArchiveRequest{Now: now}, func(advice skilllearning.ArchiveAdvice) error { return advice.Validate(now) }, func(context.Context) (plugins.ContributionBinding, error) { return binding, nil })
	if err != nil {
		return fmt.Errorf("skill learning: archive advice: %w", err)
	}
	if reply.value.InactiveSince == nil {
		return nil
	}
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	archived, err := s.archives.ArchiveIdle(ctx, now, *reply.value.InactiveSince)
	recordArchivedIdleSkills(ctx, len(archived))
	return err
}
