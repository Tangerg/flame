package pluginservices

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/runmaintenance"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

type maintenanceCall func(context.Context, plugins.ContributionBinding, runs.MaintenancePlan, run.CompletedWork) error

type maintenanceStore interface {
	CaptureMaintenance(context.Context, runs.MaintenancePlan) error
	PendingMaintenance(context.Context, identity.RunID) (runs.MaintenancePlan, bool, error)
	MaintenanceRuns(context.Context) ([]identity.RunID, error)
	AdvanceMaintenance(context.Context, identity.RunID, int) error
	CompletedRunWork(context.Context, identity.SessionID, identity.RunID) (run.CompletedWork, error)
}

type maintenanceSessions interface {
	Get(context.Context, identity.SessionID) (session.Session, error)
}

type conversationReader interface {
	Read(context.Context, identity.SessionID) ([]chat.Message, error)
}

type RunMaintenance struct {
	commands           *CommandCalls
	store              maintenanceStore
	sessions           maintenanceSessions
	conversation       conversationReader
	completionContract framevalue.JSON
	handlers           map[framevalue.JSON]maintenanceCall
}

func NewRunMaintenance(commands *CommandCalls, memory *Memory, skills *SkillLearning, store maintenanceStore, sessions maintenanceSessions, conversation conversationReader) (*RunMaintenance, error) {
	if commands == nil || memory == nil || skills == nil || lo.IsNil(store) || lo.IsNil(sessions) || lo.IsNil(conversation) {
		return nil, errors.New("run maintenance: command routing, committed work and grant owners are required")
	}
	contract, err := runmaintenance.Contract()
	if err != nil {
		return nil, err
	}
	method, err := runmaintenance.CompleteMethod()
	if err != nil {
		return nil, err
	}
	return &RunMaintenance{
		commands: commands, store: store, sessions: sessions, conversation: conversation,
		completionContract: contract.Identity(),
		handlers: map[framevalue.JSON]maintenanceCall{
			contract.Identity(): func(ctx context.Context, source plugins.ContributionBinding, plan runs.MaintenancePlan, work run.CompletedWork) error {
				request := runmaintenance.CompletedRun{
					RunID: plan.RunID.String(), SessionID: plan.SessionID.String(), ToolCalls: work.ToolCalls, Compacted: work.Compacted,
				}
				call := maintenanceInvocation(ctx, method.Name(), plan, source)
				_, err := invokeResolvedCommand[runmaintenance.CompletedRun, struct{}](call, commands, method.Name(), request, nil, func(context.Context) (plugins.ContributionBinding, error) { return source, nil }, nil)
				return err
			},
			memory.contract.Identity(): memory.maintain,
			skills.contract.Identity(): skills.maintain,
		},
	}, nil
}

// Capture joins the terminal Run transaction before a later Segment can rewrite
// the conversation or a provider selection can change.
func (m *RunMaintenance) Capture(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) error {
	installed, err := m.commands.installations.List(ctx)
	if err != nil {
		return err
	}
	selections, err := m.commands.selections.List(ctx)
	if err != nil {
		return err
	}
	plan := runs.MaintenancePlan{RunID: runID, SessionID: sessionID}
	needsConversation := false
	for _, snapshot := range installed {
		id := snapshot.Installation.ID()
		for _, contribution := range snapshot.Selected.Declaration().Contributions {
			if !contribution.AfterRun || !snapshot.Installation.ServerEnabled(contribution.Server) ||
				!selectedMaintainer(id, contribution, selections) {
				continue
			}
			plan.Maintainers = append(plan.Maintainers, runs.Maintainer{
				Release:      plugin.Dependency{InstallationID: id, Digest: snapshot.Selected.Digest()},
				Contribution: contribution.ID,
			})
			needsConversation = needsConversation || contribution.Contract != m.completionContract
		}
	}
	if len(plan.Maintainers) == 0 {
		return nil
	}
	slices.SortFunc(plan.Maintainers, func(a, b runs.Maintainer) int {
		if order := cmp.Compare(a.Release.InstallationID.String(), b.Release.InstallationID.String()); order != 0 {
			return order
		}
		return cmp.Compare(a.Contribution, b.Contribution)
	})
	current, err := m.sessions.Get(ctx, sessionID)
	if err != nil {
		return err
	}
	plan.Workspace, plan.Project = current.Workspace().Path(), current.Project()
	if needsConversation {
		messages, err := m.conversation.Read(ctx, sessionID)
		if err != nil {
			return err
		}
		plan.MessageCount, plan.Transcript = len(messages), modeladapter.RenderTranscript(messages)
	}
	return m.store.CaptureMaintenance(ctx, plan)
}

// Recovery captures only the previous process's plans before admitting new
// Runs. A live executor continues to drain its own plan.
func (m *RunMaintenance) Recovery(ctx context.Context) (func(context.Context), error) {
	ids, err := m.store.MaintenanceRuns(ctx)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) {
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			for _, err := range m.Maintain(ctx, id) {
				slog.ErrorContext(ctx, "runtime: recover completed Run maintenance", telemetry.RunID(id), telemetry.Error(err))
			}
		}
	}, nil
}

func (m *RunMaintenance) Maintain(ctx context.Context, runID identity.RunID) []error {
	plan, found, err := m.store.PendingMaintenance(ctx, runID)
	if err != nil {
		return []error{err}
	}
	if !found {
		return nil
	}
	work, err := m.store.CompletedRunWork(ctx, plan.SessionID, runID)
	if err != nil {
		return []error{err}
	}
	var failures []error
	for index, source := range plan.Maintainers {
		if ctx.Err() != nil {
			break
		}
		if err := m.invoke(ctx, source, plan, work); err != nil {
			failures = append(failures, fmt.Errorf("run maintenance: %s/%s: %w", source.Release.InstallationID, source.Contribution, err))
		}
		if ctx.Err() != nil {
			break
		}
		if err := m.store.AdvanceMaintenance(ctx, runID, len(plan.Maintainers)-index); err != nil {
			return append(failures, err)
		}
	}
	return failures
}

func (m *RunMaintenance) invoke(ctx context.Context, source runs.Maintainer, plan runs.MaintenancePlan, work run.CompletedWork) error {
	id := source.Release.InstallationID
	installed, found, err := m.commands.installations.Get(ctx, id)
	if err != nil {
		return err
	}
	if !found || installed.Selected.Digest() != source.Release.Digest {
		return plugin.ErrUnavailable
	}
	contribution, found := installed.Selected.Contribution(source.Contribution)
	if !found || !installed.Installation.ServerEnabled(contribution.Server) {
		return plugin.ErrUnavailable
	}
	server, err := installed.Installation.ServerID(contribution.Server)
	if err != nil {
		return err
	}
	binding := plugins.ContributionBinding{
		InstallationID: id, Digest: source.Release.Digest, ContributionID: source.Contribution,
		Contract: contribution.Contract, ServerID: server, ServerName: contribution.Server, Export: contribution.Export,
	}
	handler, found := m.handlers[binding.Contract]
	if !found {
		return errors.New("run maintenance: unsupported contribution contract")
	}
	return handler(ctx, binding, plan, work)
}

func selectedMaintainer(id identity.InstallationID, contribution plugin.Contribution, selections []plugin.ProviderSelection) bool {
	roles := contribution.SelectionRoles()
	return len(roles) == 0 || slices.ContainsFunc(selections, func(selection plugin.ProviderSelection) bool {
		current := selection.Snapshot()
		return current.Installation == id && current.Contribution == contribution.ID && slices.Contains(roles, current.Role)
	})
}

func maintenanceInvocation(ctx context.Context, method string, plan runs.MaintenancePlan, source plugins.ContributionBinding) context.Context {
	return operation.Start(ctx, extension.Automatic, method,
		plan.RunID.String()+"/"+source.InstallationID.String()+"/"+source.ContributionID.String())
}
