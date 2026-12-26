package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/spf13/cobra"
)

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

func requirePluginRuntime(cmd *cobra.Command, provider runtimeProvider) (pluginRuntime, error) {
	runtime, err := provider.Open(cmd)
	if err != nil {
		return nil, err
	}
	if !runtime.SupportsFeature(protocol.FeaturePlugins) {
		return nil, errors.New("runtime plugins are unavailable")
	}
	return runtime, nil
}

func newPluginsCommand(provider runtimeProvider) *cobra.Command {
	root := &cobra.Command{Use: "plugins", Short: "Manage Runtime-owned portable plugins"}
	root.AddCommand(newPluginCallCommand(provider))
	root.AddCommand(pluginRequestCommand(provider, "release", "Read a selected, staged or retained release", "Installation ID and release digest as JSON", pluginRuntime.GetPluginRelease))
	root.AddCommand(pluginRequestCommand(provider, "contract", "Inspect the operations on an exact contribution", "Original contribution source as JSON", pluginRuntime.GetPluginContract))
	root.AddCommand(pluginRequestCommand(provider, "resolve", "Inspect the current dependency or composition bindings", "A requirements owner or composition contract as JSON", pluginRuntime.ResolveBindings))
	root.AddCommand(pluginRequestCommand(provider, "point", "Resolve values of a consumer-defined point", "Owner release, point ID and attributes as JSON", pluginRuntime.ResolvePluginPoint))

	root.AddCommand(pluginListCommand(provider, "compositions", "Inspect explicit outer-to-inner plugin compositions", pluginRuntime.ListCompositions))
	root.AddCommand(pluginListCommand(provider, "roles", "Inspect explicit plugin provider choices", pluginRuntime.ListRoles))
	root.AddCommand(pluginListCommand(provider, "list", "List installations and their selected releases", pluginRuntime.ListPlugins))
	root.AddCommand(pluginListCommand(provider, "backends", "See whether the programs of the enabled plugins run", pluginRuntime.ListBackends))
	root.AddCommand(newPluginSearchCommand(provider))
	root.AddCommand(newPluginAcquireCommand(), newPluginUploadCommand(provider))
	root.AddCommand(
		pluginRequestCommand(provider, "compose", "Set explicit outer-to-inner members for a consumer contract", "Exact Runtime request as JSON", pluginRuntime.Compose),
		pluginRequestCommand(provider, "choose", "Select a declared provider without changing its enablement or private data", "Exact Runtime request as JSON", pluginRuntime.ChooseRole),
		pluginRequestCommand(provider, "install", "Install an uploaded or trusted catalog package", "Exact Runtime request as JSON", pluginRuntime.InstallPlugin),
		pluginRequestCommand(provider, "stage", "Stage a release without changing active code", "Exact Runtime request as JSON", pluginRuntime.StagePlugin),
		pluginRequestCommand(provider, "select", "Select the staged release, or the current one to discard it", "Exact Runtime request as JSON", pluginRuntime.SelectPlugin),
		pluginRequestCommand(provider, "set-management", "Follow the bundled release at startup or pin the current release", "Exact Runtime request as JSON", pluginRuntime.SetPluginManagement),
		pluginRequestCommand(provider, "track", "Follow trusted catalog updates or set catalogId to null to stop tracking", "Exact Runtime request as JSON", pluginRuntime.SetPluginReleaseTracking),
		pluginRequestCommand(provider, "configure", "Change inputs and enable or disable components of an exact selected release", "Exact Runtime request as JSON", pluginRuntime.ConfigurePlugin),
		pluginRequestCommand(provider, "set-enabled", "Enable or disable an installation with an explicit enabled value", "Exact Runtime request as JSON", pluginRuntime.SetPluginEnablement),
		pluginRequestCommand(provider, "restart", "Restart the program of an enabled plugin", "Exact Runtime request as JSON", pluginRuntime.RestartBackend),
		pluginRequestCommand(provider, "uninstall", "Remove a disabled installation while retaining private data", "Exact Runtime request as JSON", pluginRuntime.UninstallPlugin),
	)
	return root
}

func pluginListCommand[T any](provider runtimeProvider, use, short string, list func(pluginRuntime, context.Context) ([]T, error)) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		runtime, err := requirePluginRuntime(cmd, provider)
		if err != nil {
			return err
		}
		values, err := list(runtime, cmd.Context())
		if err != nil {
			return err
		}
		return writeList(cmd, values)
	}}
}

func pluginRequestCommand[R, T any](provider runtimeProvider, use, short, requestHelp string, invoke func(pluginRuntime, context.Context, R) (T, error)) *cobra.Command {
	var input string
	command := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		request, err := decodeRequest[R](input)
		if err != nil {
			return err
		}
		runtime, err := requirePluginRuntime(cmd, provider)
		if err != nil {
			return err
		}
		value, err := invoke(runtime, cmd.Context(), request)
		if err != nil {
			return err
		}
		return writeJSONLine(cmd.OutOrStdout(), value)
	}}
	command.Flags().StringVar(&input, requestFlag, "{}", requestHelp)
	return command
}

func writeList[T any](cmd *cobra.Command, values []T) error {
	return writeJSONLine(cmd.OutOrStdout(), protocol.NewPageWithCursor(values, ""))
}

func newPluginCallCommand(provider runtimeProvider) *cobra.Command {
	var input, key string
	command := &cobra.Command{Use: "call", Short: "Invoke an installed contribution through its required contract", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		request, err := decodeRequest[protocol.CallPluginRequest](input)
		if err != nil {
			return err
		}
		call := pluginRuntime.QueryPlugin
		if key != "" {
			commandID := mutation.CommandID(key)
			if err := commandID.Validate(); err != nil {
				return err
			}
			call = func(runtime pluginRuntime, ctx context.Context, request protocol.CallPluginRequest) (*protocol.PluginOutput, error) {
				if _, err := fmt.Fprintln(cmd.ErrOrStderr(), "command-id:", commandID); err != nil {
					return nil, err
				}
				return runtime.CallPlugin(ctx, request, commandID)
			}
		}
		runtime, err := requirePluginRuntime(cmd, provider)
		if err != nil {
			return err
		}
		result, err := call(runtime, cmd.Context(), request)
		if err != nil {
			return err
		}
		return writeJSONLine(cmd.OutOrStdout(), result)
	}}
	command.Flags().StringVar(&input, requestFlag, "{}", "Exact source, operation, target and input as JSON")
	command.Flags().StringVar(&key, commandIDFlag, "", "Required for a command, forbidden for a query. Check its outcome with flame commands get")
	return command
}

func decodeRequest[T any](input string) (T, error) {
	var request T
	if _, err := protocol.DecodeRequest([]byte(input), &request); err != nil {
		return request, fmt.Errorf("runtime request: %w", err)
	}
	return request, nil
}
