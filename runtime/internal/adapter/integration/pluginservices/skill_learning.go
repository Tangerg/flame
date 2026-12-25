package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"time"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"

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
	archiveErr := s.archive(ctx, binding, work.FinishedAt)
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
	library, err := s.proposals.libraryID(ctx, plan.Workspace, skills.ScopeUser)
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
	result, err := invokeResolvedCommand(mining, s.commands, method, request, boundTo(binding), services...)
	_, callbackErr := state.outcome()
	if err := errors.Join(err, callbackErr); err != nil {
		return fmt.Errorf("skill learning: mine: %w", err)
	}
	if result.Opened != nil {
		s.proposals.changed()
		recordMinedSkillProposal(ctx, result.Opened.Revises)
	}
	return nil
}

func (s *SkillLearning) archive(ctx context.Context, binding plugins.ContributionBinding, now time.Time) error {
	advice, err := s.archiveAdvice(ctx, binding, now)
	if err != nil {
		return fmt.Errorf("skill learning: archive advice: %w", err)
	}
	if advice.InactiveSince == nil {
		return nil
	}
	archived, err := s.archives.ArchiveIdle(ctx, now, *advice.InactiveSince)
	recordArchivedIdleSkills(ctx, len(archived))
	return err
}

func (s *SkillLearning) archiveAdvice(ctx context.Context, binding plugins.ContributionBinding, now time.Time) (_ skilllearning.ArchiveAdvice, returned error) {
	var zero skilllearning.ArchiveAdvice
	method, err := skilllearning.ArchiveMethod()
	if err != nil {
		return zero, err
	}
	lease, err := borrowContribution(ctx, s.commands.backends, binding)
	if err != nil {
		return zero, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	advice, err := query(ctx, binding, lease, method, skilllearning.ArchiveRequest{Now: now})
	if err != nil {
		return zero, err
	}
	return advice, advice.Validate(now)
}
