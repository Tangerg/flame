package runtimebinding

import (
	"context"
	"encoding/json/jsontext"
	"os"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/frame/sdk/go/distribution"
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

func (r *Connection) ListPluginCatalog(ctx context.Context, catalogID, search string) ([]protocol.CatalogEntry, error) {
	return catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.CatalogEntry], error) {
		return r.client.ListPluginCatalog(ctx, protocol.ListPluginCatalogRequest{PageQuery: q, CatalogID: catalogID, Search: search})
	}, func(v protocol.CatalogEntry) string { return v.CatalogID + "\x00" + v.EntryID })
}

func (r *Connection) UploadPackage(ctx context.Context, path string, commandID authoring.CommandID) (protocol.PackageSource, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return protocol.PackageSource{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return protocol.PackageSource{}, err
	}
	var data []byte
	if info.IsDir() {
		data, err = packagefile.Archive(ctx, path)
	} else {
		data, err = readUploadFile(ctx, path, distribution.DefaultLimits().MaxArchiveBytes)
	}
	if err != nil {
		return protocol.PackageSource{}, err
	}
	decision, err := r.client.StageContent(ctx, protocol.Upload{Scope: options.IdempotencyNamespace, Key: options.IdempotencyKey, Purpose: "package", MediaType: "application/zip", Name: "package.zip", Data: data})
	if err != nil {
		return protocol.PackageSource{}, classifyError(err)
	}
	return protocol.PackageSource{Kind: protocol.PackageUpload, Ref: decision.Value.Ref, SHA256: decision.Value.SHA256}, nil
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

func (r *Connection) CallPlugin(ctx context.Context, request protocol.CallPluginRequest, commandID authoring.CommandID) (*protocol.PluginOutput, error) {
	options := protocol.CommandOptions{}
	if commandID != "" {
		command, err := r.commandOptionsFor(commandID)
		if err != nil {
			return nil, err
		}
		options.IdempotencyKey = command.IdempotencyKey
		options.IdempotencyNamespace = command.IdempotencyNamespace
	}
	result, err := r.client.CallPlugin(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if result == nil {
		return nil, runtimeContractViolation("plugin call returned nil")
	}
	if err := protocol.ValidateWireTree(*result); err != nil {
		return nil, runtimeContractViolation("plugin call returned invalid response: %v", err)
	}
	return result, nil
}

func (r *Connection) ChooseRole(ctx context.Context, request protocol.ChooseRoleRequest, commandID authoring.CommandID) (*protocol.Role, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.ChooseRole(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.Role != request.Role || !sameSelection(value.Selected, request.Selected) {
		return nil, runtimeContractViolation("choose role returned a different decision")
	}
	return value, nil
}

func (r *Connection) Compose(ctx context.Context, request protocol.ComposeRequest, commandID authoring.CommandID) (*protocol.Composition, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.Compose(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.Contract != request.Contract || !slices.Equal(value.Members, request.Members) {
		return nil, runtimeContractViolation("compose returned a different decision")
	}
	return value, nil
}

func (r *Connection) InstallPlugin(ctx context.Context, request protocol.InstallPluginRequest, commandID authoring.CommandID) (*protocol.PluginInstallation, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.InstallPlugin(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.ID == "" || value.Selected.Digest == "" {
		return nil, runtimeContractViolation("install plugin returned a different decision")
	}
	return value, nil
}

func (r *Connection) StagePlugin(ctx context.Context, request protocol.StagePluginRequest, commandID authoring.CommandID) (*protocol.PluginInstallation, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.StagePlugin(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.ID != request.InstallationID || value.Staged == nil {
		return nil, runtimeContractViolation("stage plugin returned a different decision")
	}
	return value, nil
}

func (r *Connection) SelectPlugin(ctx context.Context, request protocol.SelectPluginRequest, commandID authoring.CommandID) (*protocol.PluginInstallation, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.SelectPlugin(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.ID != request.InstallationID || value.Selected.Digest != request.Release {
		return nil, runtimeContractViolation("select plugin returned a different decision")
	}
	return value, nil
}

func (r *Connection) SetPluginReleaseTracking(ctx context.Context, request protocol.SetPluginReleaseTrackingRequest, commandID authoring.CommandID) (*protocol.PluginInstallation, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.SetPluginReleaseTracking(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.ID != request.InstallationID || value.Selected.Digest != request.Release {
		return nil, runtimeContractViolation("set plugin release tracking returned a different decision")
	}
	return value, nil
}

func (r *Connection) ConfigurePlugin(ctx context.Context, request protocol.ConfigurePluginRequest, commandID authoring.CommandID) (*protocol.PluginInstallation, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.ConfigurePlugin(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.ID != request.InstallationID || value.Selected.Digest != request.Release {
		return nil, runtimeContractViolation("configure plugin returned a different decision")
	}
	return value, nil
}

func (r *Connection) SetPluginEnablement(ctx context.Context, request protocol.SetPluginEnablementRequest, commandID authoring.CommandID) (*protocol.PluginInstallation, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.SetPluginEnablement(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.ID != request.InstallationID || value.Selected.Digest != request.Release || value.Enabled != request.Enabled {
		return nil, runtimeContractViolation("set plugin enablement returned a different decision")
	}
	return value, nil
}

func (r *Connection) UninstallPlugin(ctx context.Context, request protocol.UninstallPluginRequest, commandID authoring.CommandID) (*protocol.Removed, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.UninstallPlugin(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.ID != request.InstallationID {
		return nil, runtimeContractViolation("uninstall plugin returned a different decision")
	}
	return value, nil
}

func (r *Connection) RetireCommand(ctx context.Context, request protocol.RetireCommandRequest, commandID authoring.CommandID) (*protocol.Retirement, error) {
	options, err := r.commandOptionsFor(commandID)
	if err != nil {
		return nil, err
	}
	value, err := r.client.RetireCommand(ctx, request, options)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.Key != request.Key {
		return nil, runtimeContractViolation("retire command returned a different decision")
	}
	return value, nil
}

func sameSelection(a, b *protocol.Source) bool {
	return a == b || a != nil && b != nil && *a == *b
}
