package delivery

import (
	"context"
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
)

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

	registerRealmCommand(r, HostOpenRealm, "OpenRealm", (*Handler).openRealm)
	registerRealmCommand(r, HostAcquire, "AcquireComponent", (*Handler).acquireComponent, protocol.ErrComponentInvalid, protocol.ErrBindingStale)
	registerRealmCommand(r, HostSeal, "SealRealm", (*Handler).sealRealm)
	r.registerExtension(PluginsStream, "StreamPlugin", plugins.Streaming)
	r.command(MethodMeta{
		Name: HostInvalidate, GoName: "InvalidateContribution", CapabilityRules: requires(protocol.FeaturePlugins),
		Errors: []protocol.ProblemKind{protocol.ErrBindingStale},
	}, atomicReplay((*Handler).commitInvalidation))

	r.query(MethodMeta{Name: PluginsAsset, GoName: "ReadPluginAsset", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrReleaseUnavailable, protocol.ErrAssetForbidden, protocol.ErrBindingStale}}, (*Handler).ReadPluginAsset)
	r.query(MethodMeta{Name: PluginsReadLocale, GoName: "ReadPluginLocale", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrLocaleMissing, protocol.ErrReleaseUnavailable}}, (*Handler).ReadPluginLocale)
	r.query(MethodMeta{Name: BindingsPoint, GoName: "ResolvePluginPoint", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrTargetInvalid, protocol.ErrSourceChanged, protocol.ErrContractInvalid}}, (*Handler).ResolvePluginPoint)
	r.query(MethodMeta{Name: BindingsResolve, GoName: "ResolveBindings", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrContractInvalid}}, (*Handler).ResolveBindings)
	r.registerExtension(PluginsCall, "CallPlugin", plugins.Unary)
	r.query(MethodMeta{Name: BindingsRoles, GoName: "ListRoles", CapabilityRules: requires(protocol.FeaturePlugins)}, (*Handler).ListRoles)
	r.command(MethodMeta{Name: BindingsChoose, GoName: "ChooseRole", Result: reflect.TypeFor[*protocol.Role](), CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrRoleInvalid, protocol.ErrDependencyMissing}}, atomicReplay((*Handler).commitRole))
	r.query(MethodMeta{Name: BindingsCompositions, GoName: "ListCompositions", CapabilityRules: requires(protocol.FeaturePlugins)}, (*Handler).ListCompositions)
	r.command(MethodMeta{Name: BindingsCompose, GoName: "Compose", Result: reflect.TypeFor[*protocol.Composition](), CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrCompositionInvalid, protocol.ErrDependencyMissing}}, atomicReplay((*Handler).commitComposition))
	r.query(MethodMeta{Name: PluginsRetention, GoName: "ListRetention", CapabilityRules: requires(protocol.FeaturePlugins)}, (*Handler).ListRetention)
	r.query(MethodMeta{Name: PluginsContract, GoName: "GetPluginContract", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrContractInvalid}}, (*Handler).GetPluginContract)
	r.query(MethodMeta{Name: PluginsRelease, GoName: "GetPluginRelease", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrReleaseUnavailable}}, (*Handler).GetPluginRelease)

	r.query(MethodMeta{Name: PluginsCatalog, GoName: "ListPluginCatalog", CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrCatalogUnavailable, protocol.ErrSourceUntrusted}}, (*Handler).ListPluginCatalog)
	r.query(MethodMeta{Name: PluginsList, GoName: "ListPlugins", CapabilityRules: requires(protocol.FeaturePlugins)}, (*Handler).ListPlugins)
	installation := reflect.TypeFor[*protocol.PluginInstallation]()
	meta := func(name Name, goName string, result reflect.Type, failures ...protocol.ProblemKind) MethodMeta {
		if name != PluginsInstall {
			failures = append(failures, protocol.ErrNotFound)
		}
		return MethodMeta{Name: name, GoName: goName, Result: result, CapabilityRules: requires(protocol.FeaturePlugins), Errors: failures}
	}
	r.command(meta(PluginsInstall, "InstallPlugin", installation, protocol.ErrPackageInvalid, protocol.ErrSourceUntrusted, protocol.ErrCatalogUnavailable, protocol.ErrIsolationUnavailable, protocol.ErrContentGone), atomicReplay((*Handler).commitPluginInstall))
	r.command(meta(PluginsStage, "StagePlugin", installation, protocol.ErrPackageInvalid, protocol.ErrSourceUntrusted, protocol.ErrCatalogUnavailable, protocol.ErrPluginInUse, protocol.ErrContentGone), atomicReplay((*Handler).commitPluginStage))
	r.command(meta(PluginsSelect, "SelectPlugin", installation, protocol.ErrConfigInvalid, protocol.ErrDependencyMissing, protocol.ErrReleaseUnavailable, protocol.ErrPluginInUse, protocol.ErrSourceChanged), atomicReplay((*Handler).commitPluginSelection))
	r.command(meta(PluginsSetManagement, "SetPluginManagement", installation, protocol.ErrSourceUntrusted, protocol.ErrSourceChanged), atomicReplay((*Handler).commitPluginManagement))
	r.command(meta(PluginsSetReleaseTracking, "SetPluginReleaseTracking", installation, protocol.ErrSourceUntrusted, protocol.ErrSourceChanged), atomicReplay((*Handler).commitPluginReleaseTracking))
	r.command(meta(PluginsConfigure, "ConfigurePlugin", installation, protocol.ErrConfigInvalid, protocol.ErrSecretInvalid, protocol.ErrDependencyMissing, protocol.ErrReleaseUnavailable, protocol.ErrPluginInUse, protocol.ErrSourceChanged), atomicReplay((*Handler).commitPluginConfiguration))
	r.command(meta(PluginsSetEnablement, "SetPluginEnablement", installation, protocol.ErrConfigInvalid, protocol.ErrDependencyMissing, protocol.ErrReleaseUnavailable, protocol.ErrPluginInUse, protocol.ErrSourceChanged), atomicReplay((*Handler).commitPluginEnablement))
	r.command(meta(PluginsUninstall, "UninstallPlugin", reflect.TypeFor[*protocol.Removed](), protocol.ErrPluginInUse, protocol.ErrDependencyInUse), atomicReplay((*Handler).commitPluginUninstall))
}

func (r *Registry) registerExtension(name Name, goName string, delivery plugins.Delivery) {
	meta := MethodMeta{Name: name, GoName: goName, CapabilityRules: requires(protocol.FeaturePlugins), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrBindingStale, protocol.ErrTargetInvalid, protocol.ErrOperationUnknown, protocol.ErrContractInvalid, protocol.ErrPluginRefused, protocol.ErrResultUnavailable, protocol.ErrNotFound},
		Operation: OperationExtension, Idempotency: idempotencyOwnerPlugin, Pagination: paginationNone,
		Params: reflect.TypeFor[protocol.CallPluginRequest](), Kind: kindUnary, Result: reflect.TypeFor[*protocol.PluginOutput]()}
	if delivery == plugins.Streaming {
		meta.Kind = KindStream
		meta.Result = reflect.TypeFor[*protocol.PluginStart]()
		meta.Event = reflect.TypeFor[protocol.PluginStreamEvent]()
	}
	registered := r.add(meta, nil)
	registered.prepare = func(handler *Handler, ctx context.Context, parameters any, recorded *plugin.Command) (*Method, error) {
		call, err := handler.preparePlugin(ctx, parameters.(protocol.CallPluginRequest), delivery, recorded)
		if err != nil {
			return nil, err
		}
		resolved := cloneMethodMeta(registered.Meta)
		switch call.Kind() {
		case frame.Query:
			resolved.Operation = OperationQuery
			resolved.Idempotency = idempotencyNone
		case frame.Command:
			resolved.Operation = OperationCommand
		default:
			return nil, protocol.ErrContractInvalid
		}
		return &Method{Meta: resolved, plugin: call}, nil
	}
}
