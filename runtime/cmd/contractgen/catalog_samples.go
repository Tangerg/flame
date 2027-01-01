package main

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Hand-written fixtures check wire shapes independently of schema generation.
// Only revision literals follow the protocol constants.

type contractSample struct {
	File string
	Type reflect.Type
}

func contractSamples() []contractSample {
	return []contractSample{

		{"item.user.json", reflect.TypeFor[protocol.Item]()},
		{"item.assistant.json", reflect.TypeFor[protocol.Item]()},
		{"item.tool.json", reflect.TypeFor[protocol.Item]()},
		{"item.question.json", reflect.TypeFor[protocol.Item]()},
		{"item.compaction.json", reflect.TypeFor[protocol.Item]()},
		{"content.image.json", reflect.TypeFor[protocol.Block]()},

		{"outcome.failed.json", reflect.TypeFor[protocol.Outcome]()},

		{"outcome.canceled.json", reflect.TypeFor[protocol.Outcome]()},
		{"run.detail.json", reflect.TypeFor[protocol.RunDetail]()},
		{"run.waiting.json", reflect.TypeFor[protocol.Run]()},
		{"run.child.json", reflect.TypeFor[protocol.Run]()},
		{"modelCall.json", reflect.TypeFor[protocol.ModelCall]()},
		{"method.runs.start.req.json", reflect.TypeFor[protocol.StartRunRequest]()},
		{"method.runs.start.resp.json", reflect.TypeFor[protocol.Started]()},
		{"method.runs.respond.req.json", reflect.TypeFor[protocol.RespondRunRequest]()},
		{"method.runs.respond.resp.json", reflect.TypeFor[protocol.Responded]()},

		{"session.json", reflect.TypeFor[protocol.Session]()},
		{"workspace.json", reflect.TypeFor[protocol.Workspace]()},
		{"method.sessions.create.req.json", reflect.TypeFor[protocol.CreateSessionRequest]()},
		{"method.sessions.compact.req.json", reflect.TypeFor[protocol.CompactSessionRequest]()},
		{"method.sessions.compact.resp.json", reflect.TypeFor[protocol.CompactionStarted]()},
		{"method.sessions.context.resp.json", reflect.TypeFor[protocol.SessionContext]()},
		{"method.sessions.list.resp.json", reflect.TypeFor[protocol.Page[protocol.SessionCard]]()},
		{"method.history.rollback.req.json", reflect.TypeFor[protocol.Confirmation]()},
		{"method.history.rollback.resp.json", reflect.TypeFor[protocol.RollbackResult]()},
		{"method.history.preview.req.json", reflect.TypeFor[protocol.HistoryProposal]()},
		{"method.history.export.req.json", reflect.TypeFor[protocol.ExportHistoryRequest]()},
		{"method.history.export.resp.json", reflect.TypeFor[protocol.Exported]()},
		{"method.history.previewRestore.req.json", reflect.TypeFor[protocol.PreviewRestoreRequest]()},
		{"method.history.restore.req.json", reflect.TypeFor[protocol.Confirmation]()},
		{"session.archive.json", reflect.TypeFor[protocol.Archive]()},
		{"history.trajectory.json", reflect.TypeFor[protocol.Trajectory]()},

		{"catalog.workspace.json", reflect.TypeFor[protocol.Invalidation]()},
		{"catalog.skills.json", reflect.TypeFor[protocol.Invalidation]()},
		{"catalog.mcp.json", reflect.TypeFor[protocol.Invalidation]()},
		{"catalog.contribution.json", reflect.TypeFor[protocol.Invalidation]()},
		{"catalog.plan.json", reflect.TypeFor[protocol.Invalidation]()},
		{"catalog.resync.json", reflect.TypeFor[protocol.CatalogResync]()},

		{"ws.diff.json", reflect.TypeFor[protocol.Diff]()},
		{"ws.diff.unified.json", reflect.TypeFor[protocol.Diff]()},
		{"ws.diff.summary.json", reflect.TypeFor[protocol.Diff]()},
		{"ws.diff.manifest.json", reflect.TypeFor[protocol.Diff]()},
		{"ws.fileChange.json", reflect.TypeFor[protocol.FileChange]()},
		{"ws.search.json", reflect.TypeFor[protocol.Search]()},
		{"ws.fileRead.json", reflect.TypeFor[protocol.FileRead]()},
		{"method.changes.diff.req.json", reflect.TypeFor[protocol.GetDiffRequest]()},
		{"method.changes.list.req.json", reflect.TypeFor[protocol.ListChangesRequest]()},
		{"method.changes.list.resp.json", reflect.TypeFor[protocol.Changes]()},
		{"method.files.search.req.json", reflect.TypeFor[protocol.SearchFilesRequest]()},

		{"rule.json", reflect.TypeFor[protocol.Rule]()},
		{"method.policy.get.resp.json", reflect.TypeFor[protocol.Policy]()},
		{"method.rules.list.resp.json", reflect.TypeFor[protocol.Page[protocol.Rule]]()},
		{"provider.json", reflect.TypeFor[protocol.Provider]()},
		{"method.providers.list.resp.json", reflect.TypeFor[protocol.Page[protocol.Provider]]()},
		{"model.json", reflect.TypeFor[protocol.ModelInfo]()},
		{"method.models.list.resp.json", reflect.TypeFor[protocol.Page[protocol.ModelInfo]]()},
		{"roleModel.json", reflect.TypeFor[protocol.RoleModel]()},
		{"method.usage.report.resp.json", reflect.TypeFor[protocol.UsageReport]()},

		{"method.runtime.describe.resp.json", reflect.TypeFor[protocol.DiscoverResponse]()},
		{"skill.json", reflect.TypeFor[protocol.Skill]()},
		{"managedSkill.json", reflect.TypeFor[protocol.ManagedSkill]()},
		{"skillProposal.json", reflect.TypeFor[protocol.SkillProposal]()},
		{"mcpAuthorization.json", reflect.TypeFor[protocol.MCPAuthorization]()},
		{"mcpServer.json", reflect.TypeFor[protocol.MCPServer]()},
		{"method.mcp.resources.resp.json", reflect.TypeFor[protocol.MCPResources]()},
		{"method.mcp.readResource.resp.json", reflect.TypeFor[protocol.MCPResourceContents]()},
		{"method.hooks.list.resp.json", reflect.TypeFor[protocol.Hooks]()},
		{"goal.json", reflect.TypeFor[protocol.Goal]()},
		{"failureData.json", reflect.TypeFor[protocol.FailureData]()},
		{"method.feedback.record.req.json", reflect.TypeFor[protocol.FeedbackRequest]()},
	}
}
