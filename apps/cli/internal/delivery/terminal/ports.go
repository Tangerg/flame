package terminal

import (
	"context"
	"encoding/json/jsontext"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/changefeed"
	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Runtime interface {
	RuntimeProfile
	Workspaces
	changefeed.Source
	session.TransferService
	Usage
	ModelConfiguration
	Goals
	Skills
	MCPManagement
	Plugins
	DiagnosticTools
	AuthoringContext
	Hooks
	RecordFeedback(context.Context, protocol.FeedbackRequest) error
	CaptureAttachments(context.Context, authoring.Message) ([]protocol.InputBlock, error)
	ListTaskWorktrees(context.Context, string) (protocol.TaskWorktreeCatalog, error)
	CreateTaskWorktree(context.Context, authoring.CommandID, protocol.CreateTaskWorktreeRequest) (protocol.TaskWorktree, error)
	ListSessions(context.Context, conversation.SessionQuery) (conversation.SessionPage, error)
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
	ReadSessionTranscript(context.Context, string) (conversation.SessionSnapshot, error)
	RecentAssistantReplies(context.Context, string) iter.Seq2[conversation.Block, error]
	ReadSessionRuns(context.Context, string) ([]conversation.Run, error)
	ListSessionShells(context.Context, string) ([]protocol.SessionShell, error)
	FollowSessionShell(context.Context, protocol.ReadSessionShellRequest) iter.Seq2[conversation.ShellOutput, error]
	StopSessionShell(context.Context, protocol.SessionShellRequest) error
	ReleaseSessionShell(context.Context, protocol.SessionShellRequest) error
	ReadRunTranscript(context.Context, string) ([]conversation.Block, error)
	CreateSession(context.Context, string) (conversation.Session, error)
	SetSessionDefaults(context.Context, protocol.SetSessionDefaultsRequest) (conversation.Session, error)
	SetFavorite(ctx context.Context, sessionID, version string, favorite bool) (conversation.Session, error)
	UpdateSession(context.Context, conversation.UpdateSession) (conversation.Session, error)
	ForkSession(context.Context, conversation.ForkSession, authoring.CommandID) (conversation.Session, error)
	RollbackSession(context.Context, conversation.RollbackSession) (conversation.RollbackRestoration, error)
	DeleteSession(context.Context, conversation.DeleteSession) error
	GetRunAcceptance(context.Context, protocol.GetRunAcceptanceRequest) (protocol.RunAcceptance, error)
	StartRun(context.Context, authoring.StartRun) (conversation.SegmentStream, error)
	ResumeRun(context.Context, conversation.ResumeRun) (conversation.SegmentStream, error)
	SubscribeRun(context.Context, conversation.SubscribeRun) (conversation.SegmentStream, error)
	SteerRun(context.Context, authoring.SteerRun) (protocol.Delivery, error)
	GetRun(context.Context, protocol.GetRunRequest) (*protocol.RunDetail, error)
	CancelRun(context.Context, conversation.CancelRun) (protocol.Cancellation, error)
	ListModels(context.Context) ([]protocol.Model, error)
	ApprovalPolicy
}

type ApprovalPolicy interface {
	SupportsFeature(string) bool
	GetApprovalMode(context.Context) (protocol.Policy, error)
	GetSessionApprovalMode(context.Context, string) (protocol.EffectiveMode, error)
	SetApprovalMode(context.Context, protocol.SetApprovalModeRequest) (protocol.Policy, error)
	SetPlanMode(context.Context, protocol.SetPlanModeRequest) (protocol.EffectiveMode, error)
	PutRule(context.Context, protocol.PutRuleRequest) error
	ListRules(context.Context, string) (protocol.RuleSet, error)
	RemoveRule(context.Context, protocol.RemoveRuleRequest) error
}

type Workspaces interface {
	Resolve(context.Context, string) (workspace.Workspace, error)
	List(context.Context) ([]workspace.Summary, error)
	FileSuggestions(context.Context, string, string) ([]string, error)
	Diff(context.Context, workspace.DiffRequest) (workspace.Diff, error)
	Search(context.Context, workspace.SearchRequest) (workspace.SearchResult, error)
	Files(context.Context, workspace.FilesRequest) (workspace.FileListing, error)
	Read(context.Context, workspace.ReadRequest) (workspace.FileContent, error)
	Changes(context.Context, string) ([]workspace.Change, error)
}

type WorkspaceChanges interface {
	Changes(context.Context, string) ([]workspace.Change, error)
}

type Usage interface {
	ReportUsage(context.Context, protocol.UsageReportRequest) (protocol.UsageReport, error)
}

type ModelConfiguration interface {
	Roles(context.Context) (models.Roles, error)
	SetRole(context.Context, models.Role) (models.Role, error)
	Providers(context.Context) ([]models.Provider, error)
	UpdateProvider(context.Context, models.UpdateProvider) (models.Provider, error)
	TestProvider(context.Context, string) (protocol.ProviderTestOutcome, error)
}

// MCPManagement borrows synchronous inputs and transfers owned Runtime
// observations to readers and editors. Retaining inputs requires a snapshot.
type MCPManagement interface {
	ListRules(context.Context, string) (protocol.RuleSet, error)
	ToolExposure(context.Context, protocol.MCPServerID) (protocol.MCPToolExposure, error)
	SetToolExposure(context.Context, protocol.SetMCPToolExposureRequest) error
	Servers(context.Context) ([]protocol.MCPServer, error)
	CreateServer(context.Context, authoring.CommandID, protocol.MCPServerCandidate) error
	UpdateServer(context.Context, authoring.CommandID, protocol.UpdateMCPServerRequest) error
	DeleteServer(context.Context, protocol.MCPDirectoryTarget) error
	TestServer(context.Context, protocol.MCPServerCandidate) (protocol.MCPTestOutcome, error)
	Tools(context.Context, *protocol.MCPServerID) ([]protocol.MCPTool, error)
	ReconnectServer(context.Context, protocol.MCPServerID) error
	StartAuthorization(context.Context, authoring.CommandID, protocol.MCPServerID) (mcp.AuthorizationReference, error)
	WaitForAuthorization(context.Context, mcp.AuthorizationReference) (protocol.MCPAuthorizationAttempt, error)
}

type Goals interface {
	GetGoal(context.Context, string) (protocol.Goal, bool, error)
	StartGoal(context.Context, protocol.StartGoalRequest) (protocol.Goal, error)
	UpdateGoal(context.Context, protocol.UpdateGoalRequest) (protocol.Goal, error)
	ClearGoal(context.Context, protocol.GoalTarget) error
	StopGoal(context.Context, protocol.GoalTarget) error
	ResumeGoal(context.Context, protocol.GoalTarget) (protocol.Goal, error)
}

type Skills interface {
	Discover(context.Context, string) (protocol.SkillDiscovery, error)
	InspectSkill(context.Context, string, string) (protocol.SkillDetail, error)
	Proposals(context.Context, string) ([]workspace.SkillProposal, error)
	Archive(context.Context, string) error
	Restore(context.Context, string) error
	Approve(context.Context, workspace.SkillProposalReference) error
	Reject(context.Context, workspace.SkillProposalReference) error
}

type Plugins interface {
	QueryJSON(context.Context, string, jsontext.Value) (jsontext.Value, error)
	ListPlugins(context.Context) ([]protocol.PluginInstallation, error)
	CallPlugin(context.Context, protocol.CallPluginRequest, authoring.CommandID) (*protocol.CallPluginResponse, error)
}

type DiagnosticTools interface {
	ListDiagnosticTools(context.Context) ([]workspace.DiagnosticToolDescriptor, error)
	InvokeDiagnosticTool(context.Context, workspace.DiagnosticToolInvocation) (workspace.DiagnosticToolResult, error)
}

type AuthoringContext interface {
	ListAgentDocuments(context.Context, string) ([]protocol.AgentDoc, error)
}

type Hooks interface {
	RepositoryTrust(context.Context, string) (workspace.RepositoryHookTrust, error)
	SetRepositoryTrust(context.Context, string, bool) error
}
