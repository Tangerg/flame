package delivery

import (
	"context"
	"iter"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"

	"github.com/Tangerg/frame/sdk/go"
)

const (
	pluginsNotifyChange         Name = "plugins.notifyChange"
	PluginsList                 Name = "plugins.list"
	PluginsListBrowserRetention Name = "plugins.listBrowserRetention"
	PluginsCall                 Name = "plugins.call"
	PluginsGetCommand           Name = "plugins.getCommand"
	PluginsRetireCommand        Name = "plugins.retireCommand"
	PluginsStream               Name = "plugins.stream"
	pluginsResolveRequirements  Name = "plugins.resolveRequirements"
	PluginsResolvePoint         Name = "plugins.resolvePoint"
	PluginsOpenBrowserRealm     Name = "plugins.openBrowserRealm"
	PluginsAcquireComponent     Name = "plugins.acquireComponent"
	PluginsCloseBrowserRealm    Name = "plugins.closeBrowserRealm"
	PluginsReadResource         Name = "plugins.readResource"
	PluginsReadLocale           Name = "plugins.readLocale"
	PluginsListProviders        Name = "plugins.listProviders"
	PluginsSelectProvider       Name = "plugins.selectProvider"
	pluginsListCompositions     Name = "plugins.listCompositions"
	PluginsSetComposition       Name = "plugins.setComposition"
	pluginsResolveComposition   Name = "plugins.resolveComposition"
	PluginsInstall              Name = "plugins.install"
	PluginsStage                Name = "plugins.stage"
	PluginsSelect               Name = "plugins.select"
	PluginsSetReleaseTracking   Name = "plugins.setReleaseTracking"
	PluginsConfigure            Name = "plugins.configure"
	PluginsSetEnablement        Name = "plugins.setEnablement"
	PluginsUninstall            Name = "plugins.uninstall"
)

func pluginErrors() []string {
	return []string{protocol.ErrPluginUnavailable.
		Error(), protocol.ErrPluginNotFound.
		Error(), protocol.ErrPluginInUse.
		Error(), protocol.ErrPluginDisabled.
		Error(), protocol.ErrPluginStale.
		Error(), protocol.ErrPluginCommandRetired.
		Error(),
	}
}

func registerPlugins(r *Registry) {
	r.command(MethodMeta{Name: PluginsOpenBrowserRealm, GoName: "OpenPluginBrowserRealm", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors(), Idempotency: idempotencyOwnerResponse}, func(s interface {
		OpenPluginBrowserRealm(context.Context, protocol.OpenPluginBrowserRealmRequest) (*protocol.PluginBrowserSession, error)
	}, ctx context.Context, in protocol.OpenPluginBrowserRealmRequest) (*protocol.PluginBrowserSession, error) {
		return s.OpenPluginBrowserRealm(ctx, in)
	})
	r.command(MethodMeta{Name: PluginsAcquireComponent, GoName: "AcquirePluginComponent", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors(), Idempotency: idempotencyOwnerResponse}, func(s interface {
		AcquirePluginComponent(context.Context, protocol.AcquirePluginComponentRequest) (*protocol.PluginBrowserUseGrant, error)
	}, ctx context.Context, in protocol.AcquirePluginComponentRequest) (*protocol.PluginBrowserUseGrant, error) {
		return s.AcquirePluginComponent(ctx, in)
	})
	r.commandAck(MethodMeta{Name: PluginsCloseBrowserRealm, GoName: "ClosePluginBrowserRealm", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors(), Idempotency: idempotencyOwnerResponse}, func(s interface {
		ClosePluginBrowserRealm(context.Context, protocol.ClosePluginBrowserRealmRequest) error
	}, ctx context.Context, in protocol.ClosePluginBrowserRealmRequest) error {
		return s.ClosePluginBrowserRealm(ctx, in)
	})
	r.query(MethodMeta{Name: PluginsGetCommand, GoName: "GetPluginCommand", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		GetPluginCommand(context.Context, protocol.PluginCommandRequest) (*protocol.CallPluginRequest, error)
	}, ctx context.Context, in protocol.PluginCommandRequest) (*protocol.CallPluginRequest, error) {
		return s.GetPluginCommand(ctx, in)
	})
	r.commandAck(MethodMeta{Name: PluginsRetireCommand, GoName: "RetirePluginCommand", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors(), Idempotency: idempotencyOwnerResponse}, func(s interface {
		RetirePluginCommand(context.Context, protocol.PluginCommandRequest) error
	}, ctx context.Context, in protocol.PluginCommandRequest) error {
		return s.RetirePluginCommand(ctx, in)
	})
	r.streamExtension(MethodMeta{Name: PluginsStream, GoName: "StreamPlugin", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		PreparePluginStream(context.Context, protocol.CallPluginRequest) (frame.MethodKind, func(context.Context) (struct{}, iter.Seq2[protocol.PluginStreamEvent, error], error), error)
	}, ctx context.Context, in protocol.CallPluginRequest) (frame.MethodKind, func(context.Context) (struct{}, iter.Seq2[protocol.PluginStreamEvent, error], error), error) {
		return s.PreparePluginStream(ctx, in)
	})
	r.notice(MethodMeta{
		Name: pluginsNotifyChange, GoName: "NotifyPluginChange", CapabilityRules: requires(protocol.FeaturePlugins),
		Errors: []string{protocol.ErrPluginUnavailable.Error()},
	}, func(service interface {
		NotifyPluginChange(context.Context, protocol.PluginChangeNotice) error
	}, ctx context.Context, request protocol.PluginChangeNotice) error {
		return service.NotifyPluginChange(ctx, request)
	})

	r.query(MethodMeta{Name: PluginsReadResource, GoName: "ReadPluginResource", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ReadPluginResource(context.Context, protocol.ReadPluginResourceRequest) (*protocol.PluginResource, error)
	}, ctx context.Context, in protocol.ReadPluginResourceRequest) (*protocol.PluginResource, error) {
		return s.ReadPluginResource(ctx, in)
	})
	r.query(MethodMeta{Name: PluginsReadLocale, GoName: "ReadPluginLocale", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ReadPluginLocale(context.Context, protocol.ReadPluginLocaleRequest) (*protocol.PluginLocaleCatalog, error)
	}, ctx context.Context, in protocol.ReadPluginLocaleRequest) (*protocol.PluginLocaleCatalog, error) {
		return s.ReadPluginLocale(ctx, in)
	})
	r.query(MethodMeta{Name: PluginsResolvePoint, GoName: "ResolvePluginPoint", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ResolvePluginPoint(context.Context, protocol.ResolvePluginPointRequest) (*protocol.Page[protocol.PluginPointBinding], error)
	}, ctx context.Context, in protocol.ResolvePluginPointRequest) (*protocol.Page[protocol.PluginPointBinding], error) {
		return s.ResolvePluginPoint(ctx, in)
	})
	r.query(MethodMeta{Name: pluginsResolveRequirements, GoName: "ResolvePluginRequirements", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ResolvePluginRequirements(context.Context, protocol.ResolvePluginRequirementsRequest) (*protocol.Page[protocol.PluginCollaborator], error)
	}, ctx context.Context, in protocol.ResolvePluginRequirementsRequest) (*protocol.Page[protocol.PluginCollaborator], error) {
		return s.ResolvePluginRequirements(ctx, in)
	})
	r.extension(MethodMeta{Name: PluginsCall, GoName: "CallPlugin", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		PreparePluginCall(context.Context, protocol.CallPluginRequest) (frame.MethodKind, func(context.Context) (*protocol.CallPluginResponse, error), error)
	}, ctx context.Context, in protocol.CallPluginRequest) (frame.MethodKind, func(context.Context) (*protocol.CallPluginResponse, error), error) {
		return s.PreparePluginCall(ctx, in)
	})
	r.query(MethodMeta{Name: PluginsListProviders, GoName: "ListPluginProviders", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ListPluginProviders(context.Context) (*protocol.Page[protocol.PluginProviderSelection], error)
	}, ctx context.Context, _ struct{}) (*protocol.Page[protocol.PluginProviderSelection], error) {
		return s.ListPluginProviders(ctx)
	})
	r.command(MethodMeta{Name: PluginsSelectProvider, GoName: "SelectPluginProvider", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		SelectPluginProvider(context.Context, protocol.SelectPluginProviderRequest) (*protocol.PluginProviderSelection, error)
	}, ctx context.Context, in protocol.SelectPluginProviderRequest) (*protocol.PluginProviderSelection, error) {
		return s.SelectPluginProvider(ctx, in)
	}).withOwnedReplay(atomicReplay((*Handler).commitPluginProviderSelection))
	r.query(MethodMeta{Name: pluginsListCompositions, GoName: "ListPluginCompositions", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ListPluginCompositions(context.Context) (*protocol.Page[protocol.PluginComposition], error)
	}, ctx context.Context, _ struct{}) (*protocol.Page[protocol.PluginComposition], error) {
		return s.ListPluginCompositions(ctx)
	})
	r.command(MethodMeta{Name: PluginsSetComposition, GoName: "SetPluginComposition", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		SetPluginComposition(context.Context, protocol.SetPluginCompositionRequest) (*protocol.PluginComposition, error)
	}, ctx context.Context, in protocol.SetPluginCompositionRequest) (*protocol.PluginComposition, error) {
		return s.SetPluginComposition(ctx, in)
	}).withOwnedReplay(atomicReplay((*Handler).commitPluginComposition))
	r.query(MethodMeta{Name: pluginsResolveComposition, GoName: "ResolvePluginComposition", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ResolvePluginComposition(context.Context, protocol.ResolvePluginCompositionRequest) (*protocol.Page[protocol.PluginOperationBinding], error)
	}, ctx context.Context, in protocol.ResolvePluginCompositionRequest) (*protocol.Page[protocol.PluginOperationBinding], error) {
		return s.ResolvePluginComposition(ctx, in)
	})

	r.query(MethodMeta{Name: PluginsListBrowserRetention, GoName: "ListPluginBrowserRetention", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ListPluginBrowserRetention(context.Context) (*protocol.Page[protocol.PluginBrowserRetention], error)
	}, ctx context.Context, _ struct{}) (*protocol.Page[protocol.PluginBrowserRetention], error) {
		return s.ListPluginBrowserRetention(ctx)
	})
	r.query(MethodMeta{Name: PluginsList, GoName: "ListPlugins", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ListPlugins(context.Context) (*protocol.Page[protocol.PluginInstallation], error)
	}, ctx context.Context, _ struct{}) (*protocol.Page[protocol.PluginInstallation], error) {
		return s.ListPlugins(ctx)
	})
	r.command(MethodMeta{Name: PluginsInstall, GoName: "InstallPlugin", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		InstallPlugin(context.Context, protocol.InstallPluginRequest) (*protocol.PluginReleaseRef, error)
	}, ctx context.Context, in protocol.InstallPluginRequest) (*protocol.PluginReleaseRef, error) {
		return s.InstallPlugin(ctx, in)
	}).withOwnedReplay(atomicReplay((*Handler).commitPluginInstall))
	r.command(MethodMeta{Name: PluginsStage, GoName: "StagePlugin", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		StagePlugin(context.Context, protocol.StagePluginRequest) (*protocol.PluginReleaseRef, error)
	}, ctx context.Context, in protocol.StagePluginRequest) (*protocol.PluginReleaseRef, error) {
		return s.StagePlugin(ctx, in)
	}).withOwnedReplay(atomicReplay((*Handler).commitPluginStage))
	r.command(MethodMeta{Name: PluginsSelect, GoName: "SelectPlugin", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		SelectPlugin(context.Context, protocol.PluginReleaseRef) (*protocol.PluginReleaseRef, error)
	}, ctx context.Context, in protocol.PluginReleaseRef) (*protocol.PluginReleaseRef, error) {
		return s.SelectPlugin(ctx, in)
	}).withOwnedReplay(atomicReplay((*Handler).commitPluginSelection))
	r.command(MethodMeta{Name: PluginsSetReleaseTracking, GoName: "SetPluginReleaseTracking", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		SetPluginReleaseTracking(context.Context, protocol.SetPluginReleaseTrackingRequest) (*protocol.PluginReleaseTracking, error)
	}, ctx context.Context, in protocol.SetPluginReleaseTrackingRequest) (*protocol.PluginReleaseTracking, error) {
		return s.SetPluginReleaseTracking(ctx, in)
	}).withOwnedReplay(atomicReplay((*Handler).commitPluginReleaseTracking))
	r.command(MethodMeta{Name: PluginsConfigure, GoName: "ConfigurePlugin", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		ConfigurePlugin(context.Context, protocol.ConfigurePluginRequest) (*protocol.PluginReleaseRef, error)
	}, ctx context.Context, in protocol.ConfigurePluginRequest) (*protocol.PluginReleaseRef, error) {
		return s.ConfigurePlugin(ctx, in)
	}).withOwnedReplay((*Handler).replayPluginConfiguration)
	r.command(MethodMeta{
		Name: PluginsSetEnablement, GoName: "SetPluginEnablement",
		CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors(),
	}, func(s interface {
		SetPluginEnablement(context.Context, protocol.SetPluginEnablementRequest) (*protocol.PluginEnablement, error)
	}, ctx context.Context, in protocol.SetPluginEnablementRequest) (*protocol.PluginEnablement, error) {
		return s.SetPluginEnablement(ctx, in)
	}).withOwnedReplay(atomicReplay((*Handler).commitPluginEnablement))
	r.commandAck(MethodMeta{Name: PluginsUninstall, GoName: "UninstallPlugin", CapabilityRules: requires(protocol.FeaturePlugins), Errors: pluginErrors()}, func(s interface {
		UninstallPlugin(context.Context, protocol.PluginRequest) error
	}, ctx context.Context, in protocol.PluginRequest) error {
		return s.UninstallPlugin(ctx, in)
	}).withOwnedReplay(atomicReplay((*Handler).commitPluginUninstall))
}
