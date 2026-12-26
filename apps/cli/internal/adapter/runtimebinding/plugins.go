package runtimebinding

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/frame/runtime/distribution"
)

func (r *Connection) QueryJSON(ctx context.Context, method string, input jsontext.Value) (jsontext.Value, error) {
	output, err := r.client.QueryJSON(ctx, method, input)
	return output, classifyError(err)
}

func (r *Connection) ListRoles(ctx context.Context) ([]protocol.Role, error) {
	return catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.Role], error) {
		return r.client.ListRoles(ctx, protocol.ListRolesRequest{PageQuery: q})
	}, func(v protocol.Role) string { return v.Role })
}

func (r *Connection) ListCompositions(ctx context.Context) ([]protocol.Composition, error) {
	return catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.Composition], error) {
		return r.client.ListCompositions(ctx, protocol.ListCompositionsRequest{PageQuery: q})
	}, func(v protocol.Composition) string { return v.Contract })
}

func (r *Connection) ListPlugins(ctx context.Context) ([]protocol.PluginInstallation, error) {
	return catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.PluginInstallation], error) {
		return r.client.ListPlugins(ctx, protocol.ListPluginsRequest{PageQuery: q})
	}, func(v protocol.PluginInstallation) string { return v.ID })
}

func (r *Connection) ListBackends(ctx context.Context) ([]protocol.BackendStatus, error) {
	return catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.BackendStatus], error) {
		return r.client.ListBackends(ctx, q)
	}, func(v protocol.BackendStatus) string { return v.InstallationID })
}

func (r *Connection) RestartBackend(ctx context.Context, request protocol.RestartBackendRequest) (*protocol.BackendStatus, error) {
	value, err := r.submit(ctx, "backends.restart", request, r.client.RestartBackend)
	if err != nil {
		return nil, err
	}
	if value == nil || value.InstallationID != request.InstallationID {
		return nil, runtimeContractViolation("restart backend answered for another plugin")
	}
	return value, nil
}

func (r *Connection) ListPluginCatalog(ctx context.Context, catalogID, search string) ([]protocol.CatalogEntry, error) {
	return catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.CatalogEntry], error) {
		return r.client.ListPluginCatalog(ctx, protocol.ListPluginCatalogRequest{PageQuery: q, CatalogID: catalogID, Search: search})
	}, func(v protocol.CatalogEntry) string { return v.CatalogID + "\x00" + v.EntryID })
}

func (r *Connection) UploadPackage(ctx context.Context, path string) (protocol.PackageSource, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return protocol.PackageSource{}, unreadPackage(path, localfile.Unusable(err))
	}
	var data []byte
	if info.IsDir() {
		data, err = packagefile.Archive(ctx, path)
	} else {
		data, err = localfile.Read(ctx, path, distribution.DefaultLimits().MaxArchiveBytes)
	}
	if err != nil {
		return protocol.PackageSource{}, unreadPackage(path, err)
	}
	staged, err := r.stage(ctx, protocol.Upload{Purpose: "package", MediaType: "application/zip", Name: "package.zip", Data: data})
	if err != nil {
		return protocol.PackageSource{}, err
	}
	return protocol.PackageSource{Kind: protocol.PackageUpload, Ref: staged.Ref, SHA256: staged.SHA256}, nil
}

func unreadPackage(path string, err error) error {
	return fmt.Errorf("could not read the plugin %s: %w", path, err)
}

func (r *Connection) GetPluginRelease(ctx context.Context, request protocol.ReleaseID) (*protocol.Release, error) {
	result, err := r.client.GetPluginRelease(ctx, request)
	return result, classifyError(err)
}

func (r *Connection) GetPluginContract(ctx context.Context, request protocol.GetPluginContractRequest) (*protocol.ContractDoc, error) {
	result, err := r.client.GetPluginContract(ctx, request)
	return result, classifyError(err)
}

func (r *Connection) ResolveBindings(ctx context.Context, request protocol.ResolveBindingsRequest) (*protocol.Resolved, error) {
	result, err := r.client.ResolveBindings(ctx, request)
	return result, classifyError(err)
}

func (r *Connection) ResolvePluginPoint(ctx context.Context, request protocol.ResolvePluginPointRequest) (*protocol.PointResult, error) {
	result, err := r.client.ResolvePluginPoint(ctx, request)
	return result, classifyError(err)
}

func (r *Connection) QueryPlugin(ctx context.Context, request protocol.CallPluginRequest) (*protocol.PluginOutput, error) {
	result, err := r.client.CallPlugin(ctx, request, protocol.CommandOptions{})
	return result, classifyError(err)
}

func (r *Connection) CallPlugin(ctx context.Context, request protocol.CallPluginRequest, id mutation.CommandID) (*protocol.PluginOutput, error) {
	return r.pluginCall(request).Begin(ctx, mutation.Command{ID: id})
}

const callPlugin = "plugins.call"

func (r *Connection) pluginCall(request protocol.CallPluginRequest) mutation.Delivery[*protocol.PluginOutput] {
	return r.delivery(func(ctx context.Context, options protocol.CommandOptions) (*protocol.PluginOutput, error) {
		return r.client.CallPlugin(ctx, request, options)
	}, func(record protocol.CommandLookup, scope, key string) (*protocol.PluginOutput, error) {
		return record.PluginOutput(scope, callPlugin, key, request.InvocationTarget)
	})
}

// SubmitPluginCall refuses with *journal.Unanswered while an earlier call of
// the slot has no known end, because an equal input cannot be proven.
func (r *Connection) SubmitPluginCall(ctx context.Context, slot string, request protocol.CallPluginRequest) error {
	commands, err := r.Journal()
	if err != nil {
		return err
	}
	call := journal.PluginCall{Slot: slot, Binding: request.InvocationTarget}
	_, err = commands.Reserve(journal.Write{Method: callPlugin, Action: slot, Plugin: &call}, func(command mutation.Command) (*protocol.PluginOutput, error) {
		return r.pluginCall(request).Begin(ctx, command)
	})
	return unlessDone(err)
}

// ConfirmPluginCall finds out how an earlier call ended, or keeps it from
// taking effect.
func (r *Connection) ConfirmPluginCall(ctx context.Context, id mutation.CommandID) error {
	commands, err := r.Journal()
	if err != nil {
		return err
	}
	pending, err := commands.Pending()
	if err != nil {
		return err
	}
	at := slices.IndexFunc(pending, func(entry journal.Entry) bool { return entry.Is(id) && entry.Plugin != nil })
	if at < 0 {
		return errors.New("no unconfirmed plugin command with that ID")
	}
	request := protocol.CallPluginRequest{InvocationTarget: pending[at].Plugin.Binding}
	_, err = commands.Withdraw(ctx, pending[at], r.pluginCall(request).Settlement)
	return unlessDone(err)
}

// The terminal needs proof of completion, never the private result.
func unlessDone(err error) error {
	if mutation.Done(err) {
		return nil
	}
	return err
}

func (r *Connection) ChooseRole(ctx context.Context, request protocol.ChooseRoleRequest) (*protocol.Role, error) {
	value, err := r.change(ctx, "bindings.choose", request.Role, request, r.client.ChooseRole)
	if err != nil {
		return nil, err
	}
	if value == nil || value.Role != request.Role || !sameSelection(value, request.Selected) {
		return nil, runtimeContractViolation("choose role returned a different decision")
	}
	return value, nil
}

func (r *Connection) Compose(ctx context.Context, request protocol.ComposeRequest) (*protocol.Composition, error) {
	value, err := r.change(ctx, "bindings.compose", request.Contract, request, r.client.Compose)
	if err != nil {
		return nil, err
	}
	if value == nil || value.Contract != request.Contract || !slices.EqualFunc(value.Members, request.Members, func(member protocol.CompositionMember, source protocol.Source) bool {
		return matchesSource(member.Choice, member.Resolved, member.Availability, source)
	}) {
		return nil, runtimeContractViolation("compose returned a different decision")
	}
	return value, nil
}

func (r *Connection) InstallPlugin(ctx context.Context, request protocol.InstallPluginRequest) (*protocol.PluginInstallation, error) {
	value, err := r.submit(ctx, "plugins.install", request, r.client.InstallPlugin)
	if err != nil {
		return nil, err
	}
	if value == nil || value.ID == "" || value.Selected.Digest == "" {
		return nil, runtimeContractViolation("install plugin returned a different decision")
	}
	return value, nil
}

func (r *Connection) StagePlugin(ctx context.Context, request protocol.StagePluginRequest) (*protocol.PluginInstallation, error) {
	value, err := r.change(ctx, "plugins.stage", request.InstallationID, request, r.client.StagePlugin)
	if err != nil {
		return nil, err
	}
	if value == nil || value.ID != request.InstallationID || value.Staged == nil {
		return nil, runtimeContractViolation("stage plugin returned a different decision")
	}
	return value, nil
}

func (r *Connection) SelectPlugin(ctx context.Context, request protocol.SelectPluginRequest) (*protocol.PluginInstallation, error) {
	value, err := r.change(ctx, "plugins.select", request.InstallationID, request, r.client.SelectPlugin)
	if err != nil {
		return nil, err
	}
	if value == nil || value.ID != request.InstallationID || value.Selected.Digest != request.Release {
		return nil, runtimeContractViolation("select plugin returned a different decision")
	}
	return value, nil
}

func (r *Connection) SetPluginManagement(ctx context.Context, request protocol.SetPluginManagementRequest) (*protocol.PluginInstallation, error) {
	value, err := r.change(ctx, "plugins.setManagement", request.InstallationID, request, r.client.SetPluginManagement)
	if err != nil {
		return nil, err
	}
	if value == nil || value.ID != request.InstallationID || value.Selected.Digest != request.Release || value.Management != request.Management {
		return nil, runtimeContractViolation("set plugin management returned a different decision")
	}
	return value, nil
}

func (r *Connection) SetPluginReleaseTracking(ctx context.Context, request protocol.SetPluginReleaseTrackingRequest) (*protocol.PluginInstallation, error) {
	value, err := r.change(ctx, "plugins.track", request.InstallationID, request, r.client.SetPluginReleaseTracking)
	if err != nil {
		return nil, err
	}
	if value == nil || value.ID != request.InstallationID || value.Selected.Digest != request.Release {
		return nil, runtimeContractViolation("set plugin release tracking returned a different decision")
	}
	return value, nil
}

func (r *Connection) ConfigurePlugin(ctx context.Context, request protocol.ConfigurePluginRequest) (*protocol.PluginInstallation, error) {
	value, err := r.change(ctx, "plugins.configure", request.InstallationID, request, r.client.ConfigurePlugin)
	if err != nil {
		return nil, err
	}
	if value == nil || value.ID != request.InstallationID || value.Selected.Digest != request.Release {
		return nil, runtimeContractViolation("configure plugin returned a different decision")
	}
	return value, nil
}

func (r *Connection) SetPluginEnablement(ctx context.Context, request protocol.SetPluginEnablementRequest) (*protocol.PluginInstallation, error) {
	value, err := r.change(ctx, "plugins.setEnabled", request.InstallationID, request, r.client.SetPluginEnablement)
	if err != nil {
		return nil, err
	}
	if value == nil || value.ID != request.InstallationID || value.Selected.Digest != request.Release || value.Enabled != request.Enabled {
		return nil, runtimeContractViolation("set plugin enablement returned a different decision")
	}
	return value, nil
}

func (r *Connection) UninstallPlugin(ctx context.Context, request protocol.UninstallPluginRequest) (*protocol.Removed, error) {
	value, err := r.change(ctx, "plugins.uninstall", request.InstallationID, request, r.client.UninstallPlugin)
	if err != nil {
		return nil, err
	}
	if value == nil || value.ID != request.InstallationID {
		return nil, runtimeContractViolation("uninstall plugin returned a different decision")
	}
	return value, nil
}

func sameSelection(role *protocol.Role, candidate *protocol.Source) bool {
	if candidate == nil {
		return role.Choice == nil && role.Resolved == nil && role.Availability == protocol.BindingUnselected
	}
	return role.Choice != nil && matchesSource(*role.Choice, role.Resolved, role.Availability, *candidate)
}

func matchesSource(choice protocol.BindingChoice, resolved *protocol.Source, status protocol.BindingAvailability, candidate protocol.Source) bool {
	return status == protocol.BindingAvailable && resolved != nil && *resolved == candidate &&
		choice.InstallationID == candidate.InstallationID && choice.ContributionID == candidate.ContributionID && choice.ContractDigest == candidate.ContractDigest
}
