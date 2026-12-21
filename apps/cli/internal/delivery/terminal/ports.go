package terminal

import (
	"context"
	"encoding/json/jsontext"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type CatalogChanges interface {
	Subscribe(context.Context, protocol.WatchRuntimeRequest) (iter.Seq2[protocol.CatalogEvent, error], error)
}

type Runtime interface {
	GetCommand(context.Context, protocol.GetCommandRequest) (protocol.CommandLookup, error)
	PrepareStart(context.Context, authoring.RunStartParameters) (protocol.StartTarget, error)
	StartRun(context.Context, authoring.StartRun) (protocol.Started, error)
	RespondRun(context.Context, conversation.RespondRun) (protocol.Responded, error)
	ObserveSession(context.Context, string) (conversation.Observation, error)
	PreviewApproval(context.Context, conversation.Approval, conversation.ApprovalAnswer) (*protocol.ApprovalPreview, error)
	RuntimeProfile
	Workspaces
	CatalogChanges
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
	RecordLatestFeedback(context.Context, protocol.SessionKey, protocol.Source, jsontext.Value) (string, error)
	CaptureAttachments(context.Context, authoring.Message) ([]protocol.InputBlock, error)
	ListTaskWorktrees(context.Context, string) (workspace.TaskCatalog, error)
	CreateTaskWorktree(context.Context, authoring.CommandID, protocol.CreateTaskRequest, mutation.Delivery) (workspace.TaskDirectory, error)
	ListSessions(context.Context, conversation.SessionQuery) (conversation.SessionPage, error)
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
	ReadSessionTranscript(context.Context, string) (conversation.SessionSnapshot, error)
	RecentAssistantReplies(context.Context, protocol.SessionKey) iter.Seq2[conversation.Block, error]
	ReadSessionRuns(context.Context, string) ([]conversation.Run, error)
	ListSessionShells(context.Context, string) ([]protocol.Shell, error)
	FollowSessionShell(context.Context, protocol.WatchShellRequest) iter.Seq2[conversation.ShellOutput, error]
	StopSessionShell(context.Context, protocol.ShellKey) error
	ReleaseSessionShell(context.Context, protocol.ReleaseShellRequest) error
	ReadShellCommand(context.Context, protocol.SessionKey, protocol.Shell) (string, error)
	ReadRunTranscript(context.Context, protocol.SessionKey, string) ([]conversation.Block, error)
	CreateSession(context.Context, string) (conversation.Session, error)
	SetSessionDefaults(context.Context, protocol.SetSessionDefaultsRequest) (conversation.Session, error)
	SetFavorite(ctx context.Context, sessionID, version string, favorite bool) (conversation.Session, error)
	UpdateSession(context.Context, conversation.UpdateSession) (conversation.Session, error)
	PreviewFork(context.Context, conversation.ForkSession) (protocol.Preview, error)
	ForkSession(context.Context, protocol.Preview, authoring.CommandID, mutation.Delivery) (conversation.Session, error)
	ReviewRollback(context.Context, conversation.RollbackTarget) (conversation.RollbackSession, error)
	RollbackSession(context.Context, conversation.RollbackSession, mutation.Delivery) (conversation.RollbackRestoration, error)
	DeleteSession(context.Context, conversation.DeleteSession, mutation.Delivery) error
	ReadInputDelivery(context.Context, protocol.GetInputRequest) (protocol.Delivery, error)
	SteerRun(context.Context, authoring.SteerRun) (protocol.Delivery, error)
	GetRun(context.Context, protocol.GetRunRequest) (*protocol.RunDetail, error)
	CancelRun(context.Context, conversation.CancelRun) (protocol.Cancellation, error)
	CancelOpeningRun(context.Context, conversation.CancelRun, authoring.CommandID, mutation.Delivery) (protocol.Cancellation, error)
	ListModels(context.Context) ([]protocol.ModelInfo, error)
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
	Search(context.Context, workspace.SearchRequest) (protocol.Search, error)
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
	Provider(context.Context, string) (protocol.Provider, error)
	UpdateProvider(context.Context, protocol.UpdateProviderRequest) (protocol.Provider, error)
	TestProvider(context.Context, string) (protocol.ProbeState, error)
}

// MCPManagement borrows synchronous inputs and transfers owned Runtime
// observations to readers and editors. Retaining inputs requires a snapshot.
type MCPManagement interface {
	ListRules(context.Context, string) (protocol.RuleSet, error)
	SetToolExposure(context.Context, protocol.SetMCPToolExposureRequest) error
	Servers(context.Context) ([]protocol.MCPServer, error)
	Executables(context.Context) ([]protocol.Executable, error)
	PublishedMCPTool(context.Context, string, string, string) (protocol.ToolID, error)
	CreateServer(context.Context, authoring.CommandID, protocol.MCPServerDraft, mutation.Delivery) error
	UpdateServer(context.Context, authoring.CommandID, protocol.UpdateMCPServerRequest, mutation.Delivery) error
	DeleteServer(context.Context, protocol.MCPServerTarget) error
	TestServer(context.Context, authoring.CommandID, protocol.MCPServerDraft, mutation.Delivery) (protocol.ProbeState, error)
	Tools(context.Context, string) ([]protocol.MCPTool, error)
	ReconnectServer(context.Context, protocol.MCPServerTarget) error
	StartAuthorization(context.Context, authoring.CommandID, protocol.MCPServerTarget, mutation.Delivery) (mcp.AuthorizationReference, error)
	WaitForAuthorization(context.Context, mcp.AuthorizationReference, string) (protocol.MCPAuthDetail, error)
}

type Goals interface {
	GetGoal(context.Context, protocol.SessionKey) (protocol.GoalSlot, error)
	StartGoal(context.Context, protocol.StartGoalRequest) error
	ReviseGoal(context.Context, protocol.ReviseGoalRequest) error
	ClearGoal(context.Context, protocol.GoalTarget) error
	StopGoal(context.Context, protocol.GoalTarget) error
	ResumeGoal(context.Context, protocol.GoalTarget) error
}

type Skills interface {
	Discover(context.Context, string) (protocol.Discovered, error)
	InspectSkill(context.Context, string, string) (protocol.SkillDetail, error)
	Proposals(context.Context, string) ([]protocol.SkillProposal, error)
	SetSkillState(context.Context, string, protocol.SkillState) error
	ReviewSkill(context.Context, protocol.SkillProposal, protocol.SkillDecision) (protocol.Publication, error)
}

type Plugins interface {
	QueryJSON(context.Context, string, jsontext.Value) (jsontext.Value, error)
	pluginview.Catalog
	GetCommand(context.Context, protocol.GetCommandRequest) (protocol.CommandLookup, error)
	CallPlugin(context.Context, protocol.CallPluginRequest, authoring.CommandID) (*protocol.PluginOutput, error)
}

type DiagnosticTools interface {
	ListDiagnosticTools(context.Context) ([]workspace.DiagnosticToolDescriptor, error)
	InvokeDiagnosticTool(context.Context, workspace.DiagnosticToolInvocation) (workspace.DiagnosticToolResult, error)
}

type AuthoringContext interface {
	ListAgentDocuments(context.Context, string) ([]protocol.Guidance, error)
}

type Hooks interface {
	RepositoryTrust(context.Context, string) (workspace.RepositoryHookTrust, error)
	SetRepositoryTrust(context.Context, workspace.RepositoryHookTrust, bool) error
}
