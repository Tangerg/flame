package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/spf13/cobra"
)

type pluginRuntime interface {
	ListPlugins(context.Context) ([]protocol.PluginInstallation, error)
	ListPluginCatalog(context.Context, string, string) ([]protocol.CatalogEntry, error)
	ListRoles(context.Context) ([]protocol.Role, error)
	ListCompositions(context.Context) ([]protocol.Composition, error)
	UploadPackage(context.Context, string, authoring.CommandID) (protocol.PackageSource, error)
	GetPluginRelease(context.Context, protocol.ReleaseID) (*protocol.Release, error)
	GetPluginContract(context.Context, protocol.GetPluginContractRequest) (*protocol.ContractDoc, error)
	ResolveBindings(context.Context, protocol.ResolveBindingsRequest) (*protocol.Resolved, error)
	ResolvePluginPoint(context.Context, protocol.ResolvePluginPointRequest) (*protocol.PointResult, error)
	CallPlugin(context.Context, protocol.CallPluginRequest, authoring.CommandID) (*protocol.PluginOutput, error)
	ChooseRole(context.Context, protocol.ChooseRoleRequest, authoring.CommandID) (*protocol.Role, error)
	Compose(context.Context, protocol.ComposeRequest, authoring.CommandID) (*protocol.Composition, error)
	InstallPlugin(context.Context, protocol.InstallPluginRequest, authoring.CommandID) (*protocol.PluginInstallation, error)
	StagePlugin(context.Context, protocol.StagePluginRequest, authoring.CommandID) (*protocol.PluginInstallation, error)
	SelectPlugin(context.Context, protocol.SelectPluginRequest, authoring.CommandID) (*protocol.PluginInstallation, error)
	SetPluginReleaseTracking(context.Context, protocol.SetPluginReleaseTrackingRequest, authoring.CommandID) (*protocol.PluginInstallation, error)
	ConfigurePlugin(context.Context, protocol.ConfigurePluginRequest, authoring.CommandID) (*protocol.PluginInstallation, error)
	SetPluginEnablement(context.Context, protocol.SetPluginEnablementRequest, authoring.CommandID) (*protocol.PluginInstallation, error)
	UninstallPlugin(context.Context, protocol.UninstallPluginRequest, authoring.CommandID) (*protocol.Removed, error)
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
	root.AddCommand(pluginResolveCommand(provider, "release", "Read a selected, staged or retained release", "Installation ID and release digest as JSON", pluginRuntime.GetPluginRelease))
	root.AddCommand(pluginResolveCommand(provider, "contract", "Inspect the operations on an exact contribution", "Original contribution source as JSON", pluginRuntime.GetPluginContract))
	root.AddCommand(pluginResolveCommand(provider, "resolve", "Inspect the current dependency or composition bindings", "A requirements owner or composition contract as JSON", pluginRuntime.ResolveBindings))
	root.AddCommand(pluginResolveCommand(provider, "point", "Resolve values of a consumer-defined point", "Owner release, point ID and attributes as JSON", pluginRuntime.ResolvePluginPoint))

	root.AddCommand(pluginListCommand(provider, "compositions", "Inspect explicit outer-to-inner plugin compositions", pluginRuntime.ListCompositions))
	root.AddCommand(pluginListCommand(provider, "roles", "Inspect explicit plugin provider choices", pluginRuntime.ListRoles))
	root.AddCommand(pluginListCommand(provider, "list", "List installations and their selected releases", pluginRuntime.ListPlugins))
	root.AddCommand(newPluginSearchCommand(provider))
	root.AddCommand(newPluginAcquireCommand(), newPluginUploadCommand(provider))
	root.AddCommand(
		pluginMutationCommand(provider, "compose", "Set explicit outer-to-inner members for a consumer contract", pluginRuntime.Compose),
		pluginMutationCommand(provider, "choose", "Select a declared provider without changing its enablement or private data", pluginRuntime.ChooseRole),
		pluginMutationCommand(provider, "install", "Install an uploaded or trusted catalog package", pluginRuntime.InstallPlugin),
		pluginMutationCommand(provider, "stage", "Stage a release without changing active code", pluginRuntime.StagePlugin),
		pluginMutationCommand(provider, "select", "Select a staged release when dependencies are quiescent", pluginRuntime.SelectPlugin),
		pluginMutationCommand(provider, "track", "Follow trusted catalog updates or set catalogId to null to stop tracking", pluginRuntime.SetPluginReleaseTracking),
		pluginMutationCommand(provider, "configure", "Change inputs and enable or disable components of an exact selected release", pluginRuntime.ConfigurePlugin),
		pluginMutationCommand(provider, "set-enabled", "Enable or disable an installation with an explicit enabled value", pluginRuntime.SetPluginEnablement),
		pluginMutationCommand(provider, "uninstall", "Remove a disabled installation while retaining private data", pluginRuntime.UninstallPlugin),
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

func pluginResolveCommand[R, T any](provider runtimeProvider, use, short, requestHelp string, resolve func(pluginRuntime, context.Context, R) (T, error)) *cobra.Command {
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
		value, err := resolve(runtime, cmd.Context(), request)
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
		commandID := authoring.CommandID(key)
		if commandID != "" {
			if err := commandID.Validate(); err != nil {
				return err
			}
		}
		runtime, err := requirePluginRuntime(cmd, provider)
		if err != nil {
			return err
		}
		if commandID != "" {
			if _, err := fmt.Fprintln(cmd.ErrOrStderr(), "command-id:", commandID); err != nil {
				return err
			}
		}
		result, err := runtime.CallPlugin(cmd.Context(), request, commandID)
		if err != nil {
			return err
		}
		return writeJSONLine(cmd.OutOrStdout(), result)
	}}
	command.Flags().StringVar(&input, requestFlag, "{}", "Exact source, operation, target and input as JSON")
	command.Flags().StringVar(&key, commandIDFlag, "", "Required for a command, forbidden for a query. Check its outcome with flame commands get")
	return command
}

func pluginMutationCommand[Input, Output any](provider runtimeProvider, name, description string, run func(pluginRuntime, context.Context, Input, authoring.CommandID) (Output, error)) *cobra.Command {
	return pluginCommand(provider, name, description, func(runtime pluginRuntime, cmd *cobra.Command, request Input, commandID authoring.CommandID) error {
		result, err := run(runtime, cmd.Context(), request, commandID)
		if err != nil {
			return err
		}
		return writeJSONLine(cmd.OutOrStdout(), result)
	})
}

func pluginCommand[Input any](provider runtimeProvider, name, description string, run func(pluginRuntime, *cobra.Command, Input, authoring.CommandID) error) *cobra.Command {
	var input, key string
	command := &cobra.Command{Use: name, Short: description, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		request, err := decodeRequest[Input](input)
		if err != nil {
			return err
		}
		commandID := authoring.CommandID(key)
		if commandID == "" {
			commandID = mutation.NewCommandID()
		}
		if err := commandID.Validate(); err != nil {
			return err
		}
		runtime, err := requirePluginRuntime(cmd, provider)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(cmd.ErrOrStderr(), "command-id:", commandID); err != nil {
			return err
		}
		return run(runtime, cmd, request, commandID)
	}}
	command.Flags().StringVar(&input, requestFlag, "{}", "Exact Runtime request as JSON")
	command.Flags().StringVar(&key, commandIDFlag, "", "Retain this exact identity and request for replay after an unknown acknowledgement")
	return command
}

func decodeRequest[T any](input string) (T, error) {
	var request T
	if _, err := protocol.DecodeRequest([]byte(input), &request); err != nil {
		return request, fmt.Errorf("runtime request: %w", err)
	}
	return request, nil
}
