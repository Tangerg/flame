package pluginservices

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/runmaintenance"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	framevalue "github.com/Tangerg/frame/value"
)

type maintenanceCall func(context.Context, plugins.ContributionBinding, execution.RunMaintenanceInput, run.CompletedWork) error

type RunMaintenance struct {
	commands     *CommandCalls
	readSnapshot func(context.Context, func(context.Context) error) error
	handlers     map[framevalue.JSON]maintenanceCall
}

func NewRunMaintenance(commands *CommandCalls, memory *Memory, skills *SkillLearning, readSnapshot func(context.Context, func(context.Context) error) error) (*RunMaintenance, error) {
	if commands == nil || memory == nil || skills == nil || readSnapshot == nil {
		return nil, errors.New("run maintenance: installation snapshot, command routing and grant owners are required")
	}
	contract, err := runmaintenance.Contract()
	if err != nil {
		return nil, err
	}
	method, err := runmaintenance.CompleteMethod()
	if err != nil {
		return nil, err
	}
	return &RunMaintenance{commands: commands, readSnapshot: readSnapshot, handlers: map[framevalue.JSON]maintenanceCall{
		contract.Identity(): func(ctx context.Context, source plugins.ContributionBinding, input execution.RunMaintenanceInput, work run.CompletedWork) error {
			request := runmaintenance.CompletedRun{
				RunID: input.RootRunID.String(), SessionID: input.SessionID.String(), ToolCalls: work.ToolCalls, Compacted: work.Compacted,
			}
			call := maintenanceInvocation(ctx, method.Name(), input, source)
			_, err := invokeResolvedCommand[runmaintenance.CompletedRun, struct{}](call, commands, method.Name(), request, nil, func(context.Context) (plugins.ContributionBinding, error) { return source, nil }, nil)
			return err
		},
		memory.contract.Identity(): memory.maintain,
		skills.contract.Identity(): skills.maintain,
	}}, nil
}

func (m *RunMaintenance) MaintainRun(ctx context.Context, input execution.RunMaintenanceInput, work run.CompletedWork) []error {
	c := m.commands
	var sources []plugins.ContributionBinding
	err := m.readSnapshot(ctx, func(ctx context.Context) error {
		installed, err := c.installations.List(ctx)
		if err != nil {
			return err
		}
		selections, err := c.selections.List(ctx)
		if err != nil {
			return err
		}
		for _, snapshot := range installed {
			id := snapshot.Installation.ID()
			for _, contribution := range snapshot.Selected.Declaration().Contributions {
				if !contribution.AfterRun || !snapshot.Installation.ServerEnabled(contribution.Server) ||
					!selectedMaintainer(id, contribution, selections) {
					continue
				}
				server, err := snapshot.Installation.ServerID(contribution.Server)
				if err != nil {
					return err
				}
				sources = append(sources, plugins.ContributionBinding{
					InstallationID: id, Digest: snapshot.Selected.Digest(), ContributionID: contribution.ID,
					Contract: contribution.Contract, ServerID: server, ServerName: contribution.Server, Export: contribution.Export,
				})
			}
		}
		return nil
	})
	if err != nil {
		return []error{err}
	}
	var failures []error
	slices.SortFunc(sources, func(a, b plugins.ContributionBinding) int {
		if order := cmp.Compare(a.InstallationID.String(), b.InstallationID.String()); order != 0 {
			return order
		}
		return cmp.Compare(a.ContributionID, b.ContributionID)
	})
	for _, source := range sources {
		if ctx.Err() != nil {
			break
		}
		handler, found := m.handlers[source.Contract]
		if !found {
			failures = append(failures, fmt.Errorf("run maintenance: unsupported contract from %s/%s", source.InstallationID, source.ContributionID))
			continue
		}
		if err := handler(ctx, source, input, work); err != nil {
			failures = append(failures, fmt.Errorf("run maintenance: %s/%s: %w", source.InstallationID, source.ContributionID, err))
		}
	}
	return failures
}

func selectedMaintainer(id identity.InstallationID, contribution plugin.Contribution, selections []plugin.ProviderSelection) bool {
	roles := contribution.SelectionRoles()
	return len(roles) == 0 || slices.ContainsFunc(selections, func(selection plugin.ProviderSelection) bool {
		current := selection.Snapshot()
		return current.Installation == id && current.Contribution == contribution.ID && slices.Contains(roles, current.Role)
	})
}

func maintenanceInvocation(ctx context.Context, method string, input execution.RunMaintenanceInput, source plugins.ContributionBinding) context.Context {
	return operation.Start(ctx, extension.Automatic, method,
		input.RootRunID.String()+"/"+source.InstallationID.String()+"/"+source.ContributionID.String())
}
