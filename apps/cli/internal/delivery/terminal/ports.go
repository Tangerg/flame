package terminal

import (
	"context"
	"encoding/json/jsontext"
	"iter"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type CatalogChanges interface {
	Subscribe(context.Context, protocol.WatchRuntimeRequest) (iter.Seq2[protocol.CatalogEvent, error], error)
}

type Runtime interface {
	runworkflow.Commands
	runworkflow.Observer
	ReadEarlier(context.Context, protocol.SessionKey, string) (conversation.HistoryPage, error)
	PrepareStart(context.Context, authoring.Destination) (protocol.StartTarget, error)
	// NewCommand identifies a change that the workbench keeps until its end is
	// known. The others are kept in the Journal.
	NewCommand() mutation.Command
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
	Tools
	Hooks
	RecordLatestFeedback(context.Context, protocol.SessionKey, protocol.Source, jsontext.Value) (string, error)
	CaptureAttachments(context.Context, authoring.Message, retry.Mode) ([]protocol.InputBlock, error)
	ListTaskWorktrees(context.Context, string) (workspace.TaskCatalog, error)
	CreateTaskWorktree(context.Context, protocol.CreateTaskRequest) (workspace.TaskDirectory, error)
	ListSessions(context.Context, conversation.SessionQuery) (conversation.SessionPage, error)
	ReadSessionCard(context.Context, string) (protocol.SessionCard, error)
	GetSession(context.Context, string) (conversation.View, error)
	RecentAssistantReplies(context.Context, protocol.SessionKey) iter.Seq2[conversation.Block, error]
	ReadSessionRuns(context.Context, protocol.SessionKey) ([]protocol.Run, error)
	ReadOpeningPrompts(context.Context, protocol.SessionKey) (map[string]string, error)
	ListSessionShells(context.Context, string) ([]protocol.Shell, error)
	FollowSessionShell(context.Context, protocol.WatchShellRequest) iter.Seq2[conversation.ShellOutput, error]
	StopSessionShell(context.Context, protocol.ShellKey) error
	ReleaseSessionShell(context.Context, protocol.ReleaseShellRequest) error
	ReadShellCommand(context.Context, protocol.SessionKey, protocol.Shell) (string, error)
	ReadRunTranscript(context.Context, protocol.SessionKey, string) ([]conversation.Block, error)
	CreateSession(context.Context, string) (protocol.Session, error)
	SetSessionDefaults(context.Context, protocol.SetSessionDefaultsRequest) (protocol.SessionDefaults, error)
	SetFavorite(context.Context, protocol.SetFavoriteRequest) (protocol.Preferences, error)
	AcknowledgeEffects(context.Context, conversation.Session) error
	UpdateSession(context.Context, conversation.UpdateSession) (protocol.Session, error)
	ForkFromSession(ctx context.Context, source protocol.Session, through, title string) (protocol.Session, error)
	ReviewRollback(ctx context.Context, key protocol.SessionKey, through string, scope protocol.RollbackScope) (conversation.RollbackSession, error)
	RollbackSession(conversation.RollbackSession) mutation.Delivery[conversation.RollbackRestoration]
	DeleteSession(context.Context, conversation.DeleteSession) error
	SettleDeletion(context.Context, string) (bool, error)
	ReadInputDelivery(context.Context, protocol.GetInputRequest) (protocol.Delivery, error)
	GetRun(context.Context, protocol.GetRunRequest) (*protocol.RunDetail, error)
	CancelRun(context.Context, protocol.CancelRunRequest) (protocol.Cancellation, error)
	CancelOpeningRun(context.Context, protocol.CancelRunRequest, mutation.Command) (protocol.Cancellation, error)
	ListModels(context.Context) (models.Catalog, error)
	ApprovalPolicy
}

type ApprovalPolicy interface {
	SupportsFeature(string) bool
	GetApprovalMode(context.Context) (protocol.Policy, error)
	GetSessionApprovalMode(context.Context, string) (protocol.EffectiveMode, error)
	SetApprovalMode(context.Context, protocol.SetApprovalModeRequest) (protocol.Policy, error)
	SetPlanMode(context.Context, protocol.SetPlanModeRequest) (protocol.EffectiveMode, error)
	PutRule(context.Context, protocol.PutRuleRequest) error
	ListRules(context.Context, string) ([]protocol.Rule, error)
	RemoveRule(context.Context, protocol.RuleTarget) error
}

type Workspaces interface {
	Resolve(context.Context, string) (workspace.Binding, error)
	ListWorkspaces(context.Context) ([]protocol.Workspace, error)
	FileNames(ctx context.Context, directory, folder string) (workspace.FileNames, error)
	Diff(context.Context, workspace.DiffRequest) (workspace.Diff, error)
	Search(context.Context, workspace.SearchRequest) (protocol.Search, error)
	Files(context.Context, workspace.FilesRequest) (workspace.FileListing, error)
	Read(context.Context, workspace.ReadRequest) (workspace.FileContent, error)
	Changes(context.Context, string) ([]workspace.Change, error)
}

type Usage interface {
	ReportUsage(context.Context, protocol.UsageReportRequest) (protocol.UsageReport, error)
}

type ModelConfiguration interface {
	Roles(context.Context) (models.Roles, error)
	SetRole(context.Context, models.Role) (models.Role, error)
	UpdateProvider(context.Context, protocol.UpdateProviderRequest) (protocol.Provider, error)
	TestProvider(context.Context, protocol.TestProviderRequest) (protocol.ProbeState, error)
}

// MCPManagement borrows synchronous inputs and transfers owned Runtime
// observations to readers and editors. Retaining inputs requires a snapshot.
type MCPManagement interface {
	Servers(context.Context) ([]protocol.MCPServer, error)
	Executables(context.Context) ([]protocol.Executable, error)
	CreateServer(context.Context, protocol.MCPServerDraft) error
	UpdateServer(context.Context, protocol.UpdateMCPServerRequest) error
	DeleteServer(context.Context, protocol.MCPServerTarget) error
	TestServer(context.Context, protocol.MCPServerDraft) (protocol.MCPStatus, error)
	ReconnectServer(context.Context, protocol.MCPServerTarget) error
	OpenAuthorization(context.Context, protocol.MCPServer) (mcp.AuthorizationReference, error)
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
	ListBackends(context.Context) ([]protocol.BackendStatus, error)
	RestartBackend(context.Context, protocol.RestartBackendRequest) (*protocol.BackendStatus, error)
	QueryPlugin(context.Context, protocol.CallPluginRequest) (*protocol.PluginOutput, error)
	SubmitPluginCall(ctx context.Context, slot string, request protocol.CallPluginRequest) error
	ConfirmPluginCall(context.Context, mutation.CommandID) error
	Journal() (*journal.Journal, error)
}

type Tools interface {
	ListTools(ctx context.Context, workspaceID string) ([]protocol.Tool, error)
	SetToolEnabled(context.Context, protocol.ToolSwitch) error
	InspectTool(context.Context, protocol.InspectToolRequest) (protocol.Diagnostic, error)
	ListRules(ctx context.Context, sessionID string) ([]protocol.Rule, error)
	Servers(context.Context) ([]protocol.MCPServer, error)
	ListPlugins(context.Context) ([]protocol.PluginInstallation, error)
	ListBackends(context.Context) ([]protocol.BackendStatus, error)
}

type Hooks interface {
	RepositoryTrust(context.Context, string) (workspace.RepositoryHookTrust, error)
	SetRepositoryTrust(context.Context, workspace.RepositoryHookTrust, bool) error
}
