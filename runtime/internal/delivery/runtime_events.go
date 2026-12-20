package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) observeFileChanges(observe func(func(workspaceapp.FileChangeNotice))) {
	observe(func(change workspaceapp.FileChangeNotice) {
		s.runtimeEvents.publish(protocol.RuntimeEvent{
			Type:      protocol.RuntimeFilesChanged,
			Workspace: workspaceRefFromPath(change.CWD),
			Paths:     change.Paths,
		})
	})
}

func (s *Handler) observeInvalidations(observe func(func(invalidation.Notice))) {
	observe(func(notice invalidation.Notice) {
		s.views.changed(notice)
		if event, ok := runtimeEventFor(notice); ok {
			s.runtimeEvents.publish(event)
		}
	})
}

func runtimeEventFor(notice invalidation.Notice) (protocol.RuntimeEvent, bool) {
	switch notice.Resource {
	case invalidation.Plugins:
		return protocol.RuntimeEvent{Type: protocol.RuntimePluginsChanged}, true
	case invalidation.Resync:
		return protocol.RuntimeEvent{Type: protocol.RuntimeResync, Topics: protocol.RuntimeTopics()}, true
	case invalidation.Sessions:
		return protocol.RuntimeEvent{
			Type: protocol.RuntimeSessionsChanged, SessionIDs: presentSessionIDs(notice.SessionIDs),
		}, true
	case invalidation.Runs:
		return protocol.RuntimeEvent{
			Type: protocol.RuntimeRunsChanged, SessionIDs: presentSessionIDs(notice.SessionIDs), RunIDs: presentRunIDs(notice.RunIDs),
		}, true
	case invalidation.Interrupts:
		return protocol.RuntimeEvent{
			Type: protocol.RuntimeInterruptsChanged, SessionIDs: presentSessionIDs(notice.SessionIDs), RunIDs: presentRunIDs(notice.RunIDs),
		}, true
	case invalidation.Goals:
		return protocol.RuntimeEvent{
			Type: protocol.RuntimeGoalsChanged, SessionIDs: presentSessionIDs(notice.SessionIDs),
		}, true
	case invalidation.Plan:
		return protocol.RuntimeEvent{
			Type: protocol.RuntimePlanChanged, SessionIDs: presentSessionIDs(notice.SessionIDs),
		}, true
	case invalidation.PluginData:
		return protocol.RuntimeEvent{Type: protocol.RuntimePluginDataChanged}, true
	case invalidation.Hooks:
		return protocol.RuntimeEvent{Type: protocol.RuntimeHooksChanged}, true
	case invalidation.Skills:
		return protocol.RuntimeEvent{Type: protocol.RuntimeSkillsChanged}, true
	case invalidation.MCP:
		return protocol.RuntimeEvent{
			Type: protocol.RuntimeMCPChanged, Servers: presentMCPServerIDs(notice.Servers),
		}, true
	case invalidation.Models:
		return protocol.RuntimeEvent{Type: protocol.RuntimeModelsChanged}, true
	case invalidation.Approvals:
		return protocol.RuntimeEvent{Type: protocol.RuntimeApprovalsChanged}, true
	case invalidation.Projects:
		return protocol.RuntimeEvent{Type: protocol.RuntimeProjectsChanged}, true
	case invalidation.TaskWorktrees:
		return protocol.RuntimeEvent{Type: protocol.RuntimeTaskWorktreesChanged}, true
	default:
		return protocol.RuntimeEvent{}, false
	}
}

func presentRunIDs(ids []identity.RunID) []string {
	out := make([]string, len(ids))
	for index, id := range ids {
		out[index] = id.String()
	}
	return out
}

func presentSessionIDs(ids []identity.SessionID) []string {
	out := make([]string, len(ids))
	for index, id := range ids {
		out[index] = id.String()
	}
	return out
}
