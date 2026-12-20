package main

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Hand-written fixtures check wire shapes independently of schema generation.
// Version fields follow the protocol, and the export response embeds the archive fixture.

type contractSample struct {
	File string
	Type reflect.Type
}

func contractSamples() []contractSample {
	return []contractSample{

		{"item.userMessage.json", reflect.TypeFor[protocol.Item]()},
		{"item.agentMessage.json", reflect.TypeFor[protocol.Item]()},
		{"item.toolCall.json", reflect.TypeFor[protocol.Item]()},
		{"item.question.json", reflect.TypeFor[protocol.Item]()},
		{"item.compaction.json", reflect.TypeFor[protocol.Item]()},
		{"content.image.json", reflect.TypeFor[protocol.ContentBlock]()},

		{"outcome.failed.json", reflect.TypeFor[protocol.Outcome]()},

		{"outcome.canceled.json", reflect.TypeFor[protocol.Outcome]()},
		{"runref.full.json", reflect.TypeFor[protocol.RunRef]()},
		{"runsummary.waiting.json", reflect.TypeFor[protocol.RunSummary]()},
		{"runsummary.child.json", reflect.TypeFor[protocol.RunSummary]()},
		{"method.runs.start.req.json", reflect.TypeFor[protocol.StartRunRequest]()},
		{"method.runs.start.resp.json", reflect.TypeFor[protocol.Started]()},
		{"method.runs.respond.req.json", reflect.TypeFor[protocol.RespondRunRequest]()},
		{"method.runs.respond.resp.json", reflect.TypeFor[protocol.Responded]()},

		{"session.json", reflect.TypeFor[protocol.Session]()},
		{"workspace.json", reflect.TypeFor[protocol.Workspace]()},
		{"method.sessions.create.req.json", reflect.TypeFor[protocol.CreateSessionRequest]()},
		{"method.sessions.list.resp.json", reflect.TypeFor[protocol.Page[protocol.SessionCard]]()},
		{"method.sessions.rollback.req.json", reflect.TypeFor[protocol.RollbackSessionRequest]()},
		{"method.sessions.rollback.resp.json", reflect.TypeFor[protocol.RollbackSessionResponse]()},
		{"method.sessions.fork.req.json", reflect.TypeFor[protocol.ForkSessionRequest]()},
		{"method.sessions.export.resp.json", reflect.TypeFor[protocol.ExportSessionResponse]()},
		{"session.artifact.json", reflect.TypeFor[protocol.SessionArtifact]()},

		{"rtevent.files-changed.json", reflect.TypeFor[protocol.RuntimeEvent]()},
		{"rtevent.skills-changed.json", reflect.TypeFor[protocol.RuntimeEvent]()},
		{"rtevent.mcp-changed.json", reflect.TypeFor[protocol.RuntimeEvent]()},
		{"rtevent.plugin-data-changed.json", reflect.TypeFor[protocol.RuntimeEvent]()},
		{"rtevent.plan-changed.json", reflect.TypeFor[protocol.RuntimeEvent]()},
		{"rtevent.resync.json", reflect.TypeFor[protocol.RuntimeEvent]()},

		{"ws.diff.json", reflect.TypeFor[protocol.Diff]()},
		{"ws.diff.visual.json", reflect.TypeFor[protocol.Diff]()},
		{"ws.diff.raw.json", reflect.TypeFor[protocol.Diff]()},
		{"ws.diff.truncated.json", reflect.TypeFor[protocol.Diff]()},
		{"ws.fileChange.json", reflect.TypeFor[protocol.WorkspaceFileChange]()},
		{"ws.grepResult.json", reflect.TypeFor[protocol.GrepResult]()},
		{"ws.fileContent.json", reflect.TypeFor[protocol.FileContent]()},
		{"method.getDiff.req.json", reflect.TypeFor[protocol.GetDiffRequest]()},
		{"method.listFileChanges.req.json", reflect.TypeFor[protocol.WorkspaceQuery]()},
		{"method.listFileChanges.resp.json", reflect.TypeFor[protocol.List[protocol.WorkspaceFileChange]]()},
		{"method.grep.req.json", reflect.TypeFor[protocol.GrepRequest]()},

		{"approvalRule.json", reflect.TypeFor[protocol.Rule]()},
		{"approvalMode.resp.json", reflect.TypeFor[protocol.Policy]()},
		{"approvalRules.resp.json", reflect.TypeFor[protocol.RuleSet]()},
		{"provider.json", reflect.TypeFor[protocol.Provider]()},
		{"providers.list.resp.json", reflect.TypeFor[protocol.List[protocol.Provider]]()},
		{"model.json", reflect.TypeFor[protocol.Model]()},
		{"models.list.resp.json", reflect.TypeFor[protocol.List[protocol.Model]]()},
		{"roleModel.json", reflect.TypeFor[protocol.RoleModel]()},
		{"usageReport.json", reflect.TypeFor[protocol.UsageReport]()},

		{"method.discover.resp.json", reflect.TypeFor[protocol.DiscoverResponse]()},
		{"request.meta.json", reflect.TypeFor[protocol.RequestMeta]()},
		{"skill.json", reflect.TypeFor[protocol.Skill]()},
		{"managedSkill.json", reflect.TypeFor[protocol.ManagedSkill]()},
		{"skillProposal.json", reflect.TypeFor[protocol.SkillProposal]()},
		{"agentDoc.json", reflect.TypeFor[protocol.AgentDoc]()},
		{"mcpAuthorizationAttempt.json", reflect.TypeFor[protocol.MCPAuthorizationAttempt]()},
		{"mcpServer.json", reflect.TypeFor[protocol.MCPServer]()},
		{"hooksList.json", reflect.TypeFor[protocol.HooksListResult]()},
		{"goal.json", reflect.TypeFor[protocol.Goal]()},
		{"problemData.json", reflect.TypeFor[protocol.ProblemData]()},
		{"feedback.req.json", reflect.TypeFor[protocol.FeedbackRequest]()},
	}
}
