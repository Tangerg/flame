package cmd

import (
	"context"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	acpdelivery "github.com/Tangerg/flame/apps/cli/internal/delivery/acp"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Runtime interface {
	RuntimeProfile
	sessionRuntime
	runRuntime
	approvalRuntime
	commandRuntime
	pluginRuntime
	acpdelivery.Runtime
}

type RuntimeProfile interface {
	Discovery() protocol.DiscoverResponse
	SupportsFeature(string) bool
}

type sessionRuntime interface {
	session.Catalog
	ReadSessionInfo(context.Context, string) (conversation.Session, error)
	ForkSession(context.Context, conversation.ForkSession) (protocol.Session, error)
}

type runRuntime interface {
	runworkflow.Runtime
	CaptureAttachments(context.Context, authoring.Message, retry.Mode) ([]protocol.InputBlock, error)
	GetRun(context.Context, protocol.GetRunRequest) (*protocol.RunDetail, error)
	ListRuns(context.Context, protocol.ListRunsRequest) (protocol.Page[protocol.Run], error)
}

type approvalRuntime interface {
	ListRules(context.Context, string) ([]protocol.Rule, error)
	RemoveRule(context.Context, protocol.RuleTarget) error
	GetApprovalMode(context.Context) (protocol.Policy, error)
	GetSessionApprovalMode(context.Context, string) (protocol.EffectiveMode, error)
	SetApprovalMode(context.Context, protocol.SetApprovalModeRequest) (protocol.Policy, error)
	SetPlanMode(context.Context, protocol.SetPlanModeRequest) (protocol.EffectiveMode, error)
}

type commandRuntime interface {
	GetCommand(context.Context, protocol.GetCommandRequest) (protocol.CommandLookup, error)
	RetireCommand(context.Context, protocol.RetireCommandRequest, mutation.CommandID) (*protocol.Retirement, error)
}

type pluginRuntime interface {
	ListPlugins(context.Context) ([]protocol.PluginInstallation, error)
	ListBackends(context.Context) ([]protocol.BackendStatus, error)
	RestartBackend(context.Context, protocol.RestartBackendRequest) (*protocol.BackendStatus, error)
	ListPluginCatalog(context.Context, string, string) ([]protocol.CatalogEntry, error)
	ListRoles(context.Context) ([]protocol.Role, error)
	ListCompositions(context.Context) ([]protocol.Composition, error)
	UploadPackage(context.Context, string) (protocol.PackageSource, error)
	GetPluginRelease(context.Context, protocol.ReleaseID) (*protocol.Release, error)
	GetPluginContract(context.Context, protocol.GetPluginContractRequest) (*protocol.ContractDoc, error)
	ResolveBindings(context.Context, protocol.ResolveBindingsRequest) (*protocol.Resolved, error)
	ResolvePluginPoint(context.Context, protocol.ResolvePluginPointRequest) (*protocol.PointResult, error)
	QueryPlugin(context.Context, protocol.CallPluginRequest) (*protocol.PluginOutput, error)
	CallPlugin(context.Context, protocol.CallPluginRequest, mutation.CommandID) (*protocol.PluginOutput, error)
	ChooseRole(context.Context, protocol.ChooseRoleRequest) (*protocol.Role, error)
	Compose(context.Context, protocol.ComposeRequest) (*protocol.Composition, error)
	InstallPlugin(context.Context, protocol.InstallPluginRequest) (*protocol.PluginInstallation, error)
	StagePlugin(context.Context, protocol.StagePluginRequest) (*protocol.PluginInstallation, error)
	SelectPlugin(context.Context, protocol.SelectPluginRequest) (*protocol.PluginInstallation, error)
	SetPluginManagement(context.Context, protocol.SetPluginManagementRequest) (*protocol.PluginInstallation, error)
	SetPluginReleaseTracking(context.Context, protocol.SetPluginReleaseTrackingRequest) (*protocol.PluginInstallation, error)
	ConfigurePlugin(context.Context, protocol.ConfigurePluginRequest) (*protocol.PluginInstallation, error)
	SetPluginEnablement(context.Context, protocol.SetPluginEnablementRequest) (*protocol.PluginInstallation, error)
	UninstallPlugin(context.Context, protocol.UninstallPluginRequest) (*protocol.Removed, error)
}
