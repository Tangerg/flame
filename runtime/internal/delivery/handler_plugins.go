package delivery

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func parseInstallationID(text string) (identity.InstallationID, error) {
	id, err := identity.ParseInstallation(text)
	if err != nil {
		return identity.InstallationID{}, protocol.InvalidParameters(err)
	}
	return id, nil
}

func parseReleaseDigest(text string) (framevalue.Digest, error) {
	digest, err := framevalue.ParseDigest(text)
	if err != nil {
		return framevalue.Digest{}, protocol.InvalidParameters(err)
	}
	return digest, nil
}

func parseInstallationRelease(id, digest string) (identity.InstallationID, framevalue.Digest, error) {
	installation, err := parseInstallationID(id)
	if err != nil {
		return identity.InstallationID{}, framevalue.Digest{}, err
	}
	release, err := parseReleaseDigest(digest)
	return installation, release, err
}

// wirePluginError adds a message only where it says more than the code, which
// every client words for its user.
func wirePluginError(err error) error {
	switch {
	case errors.Is(err, plugins.ErrTarget):
		return protocol.ErrTargetInvalid
	case errors.Is(err, plugins.ErrUnknownOperation):
		return protocol.ErrOperationUnknown
	case errors.Is(err, plugins.ErrDelivery):
		return protocol.ErrDeliveryMismatch
	case errors.Is(err, plugin.ErrAssetForbidden):
		return protocol.ErrAssetForbidden
	case errors.Is(err, plugins.ErrAudienceForbidden):
		return protocol.NewFailure(protocol.ErrAudienceForbidden, "", err)
	case errors.Is(err, plugin.ErrCommandRetired):
		return protocol.NewFailure(protocol.ErrCommandRetired, "", err)
	case errors.Is(err, plugin.ErrCommandUnconfirmed):
		return protocol.NewFailure(protocol.ErrDispatchUnconfirmed, "the original provider has not confirmed its result", err)
	case errors.Is(err, plugin.ErrReceiptUnavailable):
		return protocol.NewFailure(protocol.ErrResultUnavailable, "the plugin no longer has the result of this command", err)
	case errors.Is(err, plugin.ErrInvalid):
		return protocol.InvalidParameters(err)
	case errors.Is(err, plugin.ErrNotFound):
		return protocol.NewFailure(protocol.ErrNotFound, "", err)
	case errors.Is(err, plugin.ErrStale):
		return protocol.NewFailure(protocol.ErrSourceChanged, "", err)
	default:
		return err
	}
}

func (h *handler) GetPluginRelease(ctx context.Context, in protocol.ReleaseID) (*protocol.Release, error) {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return nil, err
	}
	release, err := h.Plugins.Release(ctx, plugin.Dependency{InstallationID: id, Digest: digest})
	if errors.Is(err, plugin.ErrNotFound) || errors.Is(err, plugin.ErrUnavailable) || errors.Is(err, plugin.ErrStale) {
		return nil, protocol.ErrReleaseUnavailable
	}
	if err != nil {
		return nil, err
	}

	return h.presentPluginRelease(id, release), nil
}

func (h *handler) ListPluginCatalog(ctx context.Context, in protocol.ListPluginCatalogRequest) (*protocol.Page[protocol.CatalogEntry], error) {
	entries, err := h.Plugins.Catalog(ctx, in.CatalogID, in.Search)
	if err != nil {
		return nil, wireDirectoryError(protocol.ErrInvalidParams, err)
	}
	return catalogPage(ctx, h, presentAll(entries, func(entry plugins.CatalogEntry) protocol.CatalogEntry {
		return protocol.CatalogEntry{PluginLabel: protocol.PluginLabel(entry.Label), CatalogID: entry.Source.CatalogID, EntryID: entry.Source.EntryID, Name: entry.Name, Version: entry.Version, SHA256: entry.Source.SHA256.String()}
	}), PluginsCatalog, in.PageQuery, []string{in.CatalogID, in.Search}, func(v protocol.CatalogEntry) string { return v.CatalogID + "\x00" + v.EntryID })
}

func (h *handler) ListPlugins(ctx context.Context, in protocol.ListPluginsRequest) (*protocol.Page[protocol.PluginInstallation], error) {
	records, err := h.Plugins.List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]protocol.PluginInstallation, 0, len(records))
	for _, inspection := range records {
		if in.InstallationID != "" && inspection.View.ID.String() != in.InstallationID || in.Enabled != nil && inspection.View.Enabled != *in.Enabled {
			continue
		}
		result = append(result, *presentInstallation(inspection))
	}
	return catalogPage(ctx, h, result, PluginsList, in.PageQuery, []any{in.InstallationID, in.Enabled}, func(v protocol.PluginInstallation) string { return v.ID })
}

func (h *handler) packageInput(ctx context.Context, in protocol.PackageSource) (plugins.PackageInput, error) {
	digest, err := parseReleaseDigest(in.SHA256)
	if err != nil {
		return plugins.PackageInput{}, err
	}
	input := plugins.PackageInput{Source: plugin.PackageSource{CatalogID: in.CatalogID, EntryID: in.EntryID, Ref: in.Ref, SHA256: digest}}
	if in.Kind == protocol.PackageUpload {
		content, err := readStagedContent(ctx, h.Store, in.Ref)
		if errors.Is(err, ErrContentGone) {
			return input, protocol.ErrContentGone
		}
		if err != nil {
			return input, err
		}
		if content.Purpose != string(protocol.ContentPackage) || content.SHA256 != in.SHA256 {
			return input, protocol.ErrPackageInvalid
		}
		input.Archive = content.Data
	}
	return input, nil
}

func (o atomicOutcome) installation() operation.Reply[plugins.Inspection] {
	return atomicReply(o.complete, func(inspection plugins.Inspection) ([]byte, error) {
		return encodeAtomicResult(o.method, presentInstallation(inspection))
	})
}

// Each failure of the plugin directory means the same for every command.
var directoryProblems = []struct {
	cause error
	kind  protocol.ProblemKind
}{
	{plugin.ErrVersionConflict, protocol.ErrVersionConflict},
	{plugin.ErrNotFound, protocol.ErrNotFound},
	{plugin.ErrUntrusted, protocol.ErrSourceUntrusted},
	{plugin.ErrCatalog, protocol.ErrCatalogUnavailable},
	{plugin.ErrIsolation, protocol.ErrIsolationUnavailable},
	{plugin.ErrInUse, protocol.ErrPluginInUse},
	{plugin.ErrDependencyInUse, protocol.ErrDependencyInUse},
	{plugin.ErrStale, protocol.ErrSourceChanged},
	{plugin.ErrUnavailable, protocol.ErrReleaseUnavailable},
}

// wireDirectoryError tells why a command about the plugin directory failed. The
// refused kind says what a refusal is about.
func wireDirectoryError(refused protocol.ProblemKind, err error) error {
	if refusal, found := errors.AsType[*plugin.Refusal](err); found {
		return protocol.NewFailure(refused, refusal.Reason(), err)
	}
	if errors.Is(err, plugins.ErrDependencyMissing) {
		return missingPlugin(protocol.ErrDependencyMissing, err)
	}
	for _, problem := range directoryProblems {
		if errors.Is(err, problem.cause) {
			return protocol.NewFailure(problem.kind, "", err)
		}
	}
	if errors.Is(err, plugin.ErrInvalid) {
		return protocol.InvalidParameters(err)
	}
	return err
}

func (h *handler) commitPluginInstall(ctx context.Context, in protocol.InstallPluginRequest, o atomicOutcome) error {
	input, err := h.packageInput(ctx, in.Source)
	if err == nil {
		err = h.Plugins.Install(ctx, plugins.InstallRequest{PackageInput: input, RequireIsolation: in.Isolated != nil && *in.Isolated}, o.installation())
	}
	return wireDirectoryError(protocol.ErrPackageInvalid, err)
}

func (h *handler) commitPluginStage(ctx context.Context, in protocol.StagePluginRequest, o atomicOutcome) error {
	id, err := parseInstallationID(in.InstallationID)
	if err != nil {
		return err
	}
	input, err := h.packageInput(ctx, in.Source)
	if err == nil {
		err = h.Plugins.Stage(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, input, o.installation())
	}
	return wireDirectoryError(protocol.ErrPackageInvalid, err)
}

func (h *handler) commitPluginSelection(ctx context.Context, in protocol.SelectPluginRequest, o atomicOutcome) error {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err == nil {
		err = h.Plugins.Select(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, digest, o.installation())
	}
	return wireDirectoryError(protocol.ErrConfigInvalid, err)
}

func (h *handler) commitPluginManagement(ctx context.Context, in protocol.SetPluginManagementRequest, o atomicOutcome) error {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return err
	}
	return wireDirectoryError(protocol.ErrInvalidParams, h.Plugins.SetManagement(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, digest, plugin.Management(in.Management), o.installation()))
}

func (h *handler) commitPluginReleaseTracking(ctx context.Context, in protocol.SetPluginReleaseTrackingRequest, o atomicOutcome) error {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return err
	}
	var catalog string
	if in.CatalogID != nil {
		catalog = *in.CatalogID
		if catalog == "" {
			return protocol.ErrSourceUntrusted
		}
	}
	return wireDirectoryError(protocol.ErrInvalidParams, h.Plugins.SetReleaseTracking(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, digest, catalog, o.installation()))
}

func (h *handler) commitPluginEnablement(ctx context.Context, in protocol.SetPluginEnablementRequest, o atomicOutcome) error {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err == nil {
		err = h.Plugins.SetEnablement(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, digest, in.Enabled, o.installation())
	}
	return wireDirectoryError(protocol.ErrConfigInvalid, err)
}

func (h *handler) commitPluginUninstall(ctx context.Context, in protocol.UninstallPluginRequest, o atomicOutcome) error {
	id, err := parseInstallationID(in.InstallationID)
	if err != nil {
		return err
	}
	reply := atomicReply(o.complete, func(struct{}) ([]byte, error) {
		return encodeAtomicResult(o.method, &protocol.Removed{ID: in.InstallationID, RemovedAt: time.Now().UTC()})
	})
	return wireDirectoryError(protocol.ErrInvalidParams, h.Plugins.Uninstall(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, reply))
}
