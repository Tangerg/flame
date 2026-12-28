package delivery

import "github.com/Tangerg/flame/sdk/go/protocol"

const (
	HostInvalidate            Name = "host.invalidate"
	PluginsCatalog            Name = "plugins.catalog"
	PluginsList               Name = "plugins.list"
	PluginsContract           Name = "plugins.contract"
	PluginsRelease            Name = "plugins.release"
	PluginsRetention          Name = "plugins.retention"
	PluginsCall               Name = "plugins.call"
	PluginsStream             Name = "plugins.stream"
	BindingsResolve           Name = "bindings.resolve"
	BindingsPoint             Name = "bindings.point"
	HostOpenRealm             Name = "host.openRealm"
	HostAcquire               Name = "host.acquire"
	HostSeal                  Name = "host.seal"
	PluginsAsset              Name = "plugins.asset"
	PluginsReadLocale         Name = "plugins.locale"
	BindingsRoles             Name = "bindings.roles"
	BindingsChoose            Name = "bindings.choose"
	BindingsCompositions      Name = "bindings.compositions"
	BindingsCompose           Name = "bindings.compose"
	PluginsInstall            Name = "plugins.install"
	PluginsStage              Name = "plugins.stage"
	PluginsSelect             Name = "plugins.select"
	PluginsSetManagement      Name = "plugins.setManagement"
	PluginsSetReleaseTracking Name = "plugins.track"
	PluginsConfigure          Name = "plugins.configure"
	PluginsSetEnablement      Name = "plugins.setEnabled"
	PluginsUninstall          Name = "plugins.uninstall"
)

func registerPlugins(r *Registry) {
	registerRealmCommand(r, HostOpenRealm, "OpenRealm", (*handler).openRealm)
	registerRealmCommand(r, HostAcquire, "AcquireComponent", (*handler).acquireComponent, protocol.ErrComponentInvalid, protocol.ErrBindingStale)
	registerRealmCommand(r, HostSeal, "SealRealm", (*handler).sealRealm)
	r.registerExtension(PluginsStream, "StreamPlugin", stream[protocol.CallPluginRequest, *protocol.PluginStart, protocol.PluginStreamEvent]())
	r.command[struct{}](MethodMeta{
		Name: HostInvalidate, GoName: "InvalidateContribution", CapabilityRules: requires(protocol.FeaturePlugins),
		Errors: []protocol.ProblemKind{protocol.ErrBindingStale},
	}, atomicReplay((*handler).commitInvalidation))

	r.query(MethodMeta{Name: PluginsAsset, GoName: "ReadPluginAsset", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrReleaseUnavailable, protocol.ErrAssetForbidden, protocol.ErrBindingStale}}, (*handler).ReadPluginAsset)
	r.query(MethodMeta{Name: PluginsReadLocale, GoName: "ReadPluginLocale", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrLocaleMissing, protocol.ErrReleaseUnavailable}}, (*handler).ReadPluginLocale)
	r.query(MethodMeta{Name: BindingsPoint, GoName: "ResolvePluginPoint", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrTargetInvalid, protocol.ErrSourceChanged, protocol.ErrContractInvalid}}, (*handler).ResolvePluginPoint)
	r.query(MethodMeta{Name: BindingsResolve, GoName: "ResolveBindings", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrContractInvalid}}, (*handler).ResolveBindings)
	r.registerExtension(PluginsCall, "CallPlugin", unary[protocol.CallPluginRequest, *protocol.PluginOutput]())
	r.query(MethodMeta{Name: BindingsRoles, GoName: "ListRoles", CapabilityRules: requires(protocol.FeaturePlugins)}, (*handler).ListRoles)
	r.command[*protocol.Role](MethodMeta{Name: BindingsChoose, GoName: "ChooseRole", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrRoleInvalid, protocol.ErrDependencyMissing}}, atomicReplay((*handler).commitRole))
	r.query(MethodMeta{Name: BindingsCompositions, GoName: "ListCompositions", CapabilityRules: requires(protocol.FeaturePlugins)}, (*handler).ListCompositions)
	r.command[*protocol.Composition](MethodMeta{Name: BindingsCompose, GoName: "Compose", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrCompositionInvalid, protocol.ErrDependencyMissing}}, atomicReplay((*handler).commitComposition))
	r.query(MethodMeta{Name: PluginsRetention, GoName: "ListRetention", CapabilityRules: requires(protocol.FeaturePlugins)}, (*handler).ListRetention)
	r.query(MethodMeta{Name: PluginsContract, GoName: "GetPluginContract", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrContractInvalid}}, (*handler).GetPluginContract)
	r.query(MethodMeta{Name: PluginsRelease, GoName: "GetPluginRelease", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrReleaseUnavailable}}, (*handler).GetPluginRelease)

	r.query(MethodMeta{Name: PluginsCatalog, GoName: "ListPluginCatalog", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrCatalogUnavailable, protocol.ErrSourceUntrusted}}, (*handler).ListPluginCatalog)
	r.query(MethodMeta{Name: PluginsList, GoName: "ListPlugins", CapabilityRules: requires(protocol.FeaturePlugins)}, (*handler).ListPlugins)
	meta := func(name Name, goName string, failures ...protocol.ProblemKind) MethodMeta {
		if name != PluginsInstall {
			failures = append(failures, protocol.ErrNotFound)
		}
		return MethodMeta{Name: name, GoName: goName, CapabilityRules: requires(protocol.FeaturePlugins), Errors: failures}
	}
	r.command[*protocol.PluginInstallation](meta(PluginsInstall, "InstallPlugin", protocol.ErrPackageInvalid, protocol.ErrSourceUntrusted, protocol.ErrCatalogUnavailable, protocol.ErrIsolationUnavailable, protocol.ErrContentGone), atomicReplay((*handler).commitPluginInstall))
	r.command[*protocol.PluginInstallation](meta(PluginsStage, "StagePlugin", protocol.ErrPackageInvalid, protocol.ErrSourceUntrusted, protocol.ErrCatalogUnavailable, protocol.ErrPluginInUse, protocol.ErrContentGone), atomicReplay((*handler).commitPluginStage))
	r.command[*protocol.PluginInstallation](meta(PluginsSelect, "SelectPlugin", protocol.ErrConfigInvalid, protocol.ErrDependencyMissing, protocol.ErrReleaseUnavailable, protocol.ErrPluginInUse, protocol.ErrSourceChanged), atomicReplay((*handler).commitPluginSelection))
	r.command[*protocol.PluginInstallation](meta(PluginsSetManagement, "SetPluginManagement", protocol.ErrSourceUntrusted, protocol.ErrSourceChanged), atomicReplay((*handler).commitPluginManagement))
	r.command[*protocol.PluginInstallation](meta(PluginsSetReleaseTracking, "SetPluginReleaseTracking", protocol.ErrSourceUntrusted, protocol.ErrSourceChanged), atomicReplay((*handler).commitPluginReleaseTracking))
	r.command[*protocol.PluginInstallation](meta(PluginsConfigure, "ConfigurePlugin", protocol.ErrConfigInvalid, protocol.ErrSecretInvalid, protocol.ErrDependencyMissing, protocol.ErrReleaseUnavailable, protocol.ErrPluginInUse, protocol.ErrSourceChanged), atomicReplay((*handler).commitPluginConfiguration))
	r.command[*protocol.PluginInstallation](meta(PluginsSetEnablement, "SetPluginEnablement", protocol.ErrConfigInvalid, protocol.ErrDependencyMissing, protocol.ErrReleaseUnavailable, protocol.ErrPluginInUse, protocol.ErrSourceChanged), atomicReplay((*handler).commitPluginEnablement))
	r.command[*protocol.Removed](meta(PluginsUninstall, "UninstallPlugin", protocol.ErrPluginInUse, protocol.ErrDependencyInUse), atomicReplay((*handler).commitPluginUninstall))
}

func (r *Registry) registerExtension(name Name, goName string, sig signature) {
	r.add(MethodMeta{
		Name: name, GoName: goName, CapabilityRules: requires(protocol.FeaturePlugins),
		Errors: []protocol.ProblemKind{
			protocol.ErrSourceChanged, protocol.ErrBindingStale, protocol.ErrTargetInvalid,
			protocol.ErrOperationUnknown, protocol.ErrContractInvalid, protocol.ErrPluginRefused,
			protocol.ErrResultUnavailable, protocol.ErrNotFound,
		},
	}, pluginExtension, sig, nil)
}
