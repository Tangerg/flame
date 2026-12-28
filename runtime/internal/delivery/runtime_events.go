package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *handler) observeNotificationSources() {
	s.ShellChanges(func(sessionID string) {
		for _, topic := range CatalogTopics(invalidation.Shells) {
			s.runtimeEvents.publish(catalogChange{name: topic, session: sessionID})
		}
	})
	s.FileChanges(func(change workspaceapp.FileChangeNotice) {
		for _, topic := range CatalogTopics(invalidation.WorkspaceFiles) {
			s.runtimeEvents.publish(catalogChange{name: topic, root: change.CWD, paths: change.Paths})
		}
	})
	s.Invalidations(func(notice invalidation.Notice) {
		s.views.changed(notice)
		if notice.Resource == invalidation.Resync {
			s.runtimeEvents.resync()
			return
		}
		for _, topic := range CatalogTopics(notice.Resource) {
			s.publishCatalogChange(topic, notice)
		}
	})
}

func (s *handler) publishCatalogChange(topic protocol.TopicName, n invalidation.Notice) {
	change := catalogChange{name: topic, source: n.Source, changedSources: n.ChangedSources, project: n.ProjectID.String(), previous: n.Previous}
	if !n.ProjectID.IsZero() {
		change.ref = protocol.Ref{Type: "Project", ID: n.ProjectID.String()}
	}
	switch {
	case topic == protocol.TopicMCP && len(n.Servers) > 0:
		for _, name := range n.Servers {
			change.ref = protocol.Ref{Type: "Server", ID: name.String()}
			s.runtimeEvents.publish(change)
		}
	case (topic == protocol.TopicRuns || topic == protocol.TopicRequests) && len(n.RunIDs) > 0 && len(n.SessionIDs) <= 1:
		if len(n.SessionIDs) == 1 {
			change.session = n.SessionIDs[0].String()
		}
		for _, run := range n.RunIDs {
			change.ref = protocol.Ref{Type: "Run", ID: run.String()}
			s.runtimeEvents.publish(change)
		}
	case len(n.SessionIDs) > 0:
		for _, id := range n.SessionIDs {
			change.session = id.String()
			s.runtimeEvents.publish(change)
		}
	default:
		s.runtimeEvents.publish(change)
	}
}

// CatalogTopics drives both delivery and the published runtime.watch contract.
// A command can change several resources, or none on replay.
func CatalogTopics(resource invalidation.Resource) []protocol.TopicName {
	switch resource {
	case invalidation.WorkspaceFiles:
		return []protocol.TopicName{protocol.TopicWorkspace}
	case invalidation.Shells:
		return []protocol.TopicName{protocol.TopicShells}
	case invalidation.Plugins:
		return []protocol.TopicName{protocol.TopicPlugins}
	case invalidation.Backends:
		return []protocol.TopicName{protocol.TopicBackends}
	case invalidation.Bindings:
		return []protocol.TopicName{protocol.TopicBindings}
	case invalidation.Sessions:
		return []protocol.TopicName{protocol.TopicSessions, protocol.TopicWorkspaces}
	case invalidation.View:
		return []protocol.TopicName{protocol.TopicTrajectory}
	case invalidation.Runs:
		return []protocol.TopicName{protocol.TopicRuns, protocol.TopicTrajectory, protocol.TopicBackground}
	case invalidation.Interrupts:
		return []protocol.TopicName{protocol.TopicRequests}
	case invalidation.Goals:
		return []protocol.TopicName{protocol.TopicGoals}
	case invalidation.Plan:
		return []protocol.TopicName{protocol.TopicPlan}
	case invalidation.PluginData:
		return []protocol.TopicName{protocol.TopicContribution}
	case invalidation.Hooks:
		return []protocol.TopicName{protocol.TopicHooks}
	case invalidation.Skills:
		return []protocol.TopicName{protocol.TopicSkills}
	case invalidation.MCP:
		return []protocol.TopicName{protocol.TopicMCP}
	case invalidation.Tools:
		return []protocol.TopicName{protocol.TopicTools}
	case invalidation.Models:
		return []protocol.TopicName{protocol.TopicModels}
	case invalidation.Approvals:
		return []protocol.TopicName{protocol.TopicPolicy}
	case invalidation.Usage:
		return []protocol.TopicName{protocol.TopicUsage, protocol.TopicTrajectory}
	case invalidation.Feedback:
		return []protocol.TopicName{protocol.TopicFeedback, protocol.TopicTrajectory}
	case invalidation.Settings:
		return []protocol.TopicName{protocol.TopicSettings}
	case invalidation.Background:
		return []protocol.TopicName{protocol.TopicBackground}
	case invalidation.Components:
		return []protocol.TopicName{protocol.TopicComponents}
	case invalidation.Projects:
		return []protocol.TopicName{protocol.TopicProjects, protocol.TopicBackground, protocol.TopicSessions}
	case invalidation.TaskWorktrees:
		return []protocol.TopicName{protocol.TopicTasks, protocol.TopicWorkspaces}
	default:
		return nil
	}
}
