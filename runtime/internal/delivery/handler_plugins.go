package delivery

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/frame/runtime/distribution"
	frame "github.com/Tangerg/frame/sdk/go"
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
	case errors.Is(err, plugin.ErrUnavailable), errors.Is(err, plugin.ErrDisabled), errors.Is(err, plugin.ErrInUse):
		return protocol.NewFailure(protocol.ErrPluginUnavailable, "", err)
	case errors.Is(err, plugin.ErrNotFound):
		return protocol.NewFailure(protocol.ErrNotFound, "", err)
	case errors.Is(err, plugin.ErrStale):
		return protocol.NewFailure(protocol.ErrSourceChanged, "", err)
	default:
		return err
	}
}

func (s *Handler) GetPluginRelease(ctx context.Context, in protocol.ReleaseID) (*protocol.Release, error) {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return nil, err
	}
	release, err := s.plugins.Release(ctx, plugin.Dependency{InstallationID: id, Digest: digest})
	if errors.Is(err, plugin.ErrNotFound) || errors.Is(err, plugin.ErrUnavailable) || errors.Is(err, plugin.ErrDisabled) || errors.Is(err, plugin.ErrStale) {
		return nil, protocol.ErrReleaseUnavailable
	}
	if err != nil {
		return nil, err
	}

	return s.presentPluginRelease(in, release)
}

func (s *Handler) ListPluginCatalog(ctx context.Context, in protocol.ListPluginCatalogRequest) (*protocol.Page[protocol.CatalogEntry], error) {
	entries, err := s.plugins.Catalog(ctx, in.CatalogID, in.Search)
	if err != nil {
		return nil, protocol.ErrCatalogUnavailable
	}
	return catalogPage(ctx, s, presentAll(entries, func(entry plugins.CatalogEntry) protocol.CatalogEntry {
		return protocol.CatalogEntry{PluginLabel: protocol.PluginLabel(entry.Label), CatalogID: entry.Source.CatalogID, EntryID: entry.Source.EntryID, Name: entry.Name, Version: entry.Version, SHA256: entry.Source.SHA256.String(), Trusted: true}
	}), PluginsCatalog, in.PageQuery, []string{in.CatalogID, in.Search}, func(v protocol.CatalogEntry) string { return v.CatalogID + "\x00" + v.EntryID })
}

func (s *Handler) ListPlugins(ctx context.Context, in protocol.ListPluginsRequest) (*protocol.Page[protocol.PluginInstallation], error) {
	records, err := s.plugins.List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]protocol.PluginInstallation, 0, len(records))
	for _, inspection := range records {
		if in.InstallationID != "" && inspection.View.ID.String() != in.InstallationID || in.Enabled != nil && inspection.View.Enabled != *in.Enabled {
			continue
		}
		value, err := presentInstallation(inspection)
		if err != nil {
			return nil, err
		}
		result = append(result, *value)
	}
	return catalogPage(ctx, s, result, PluginsList, in.PageQuery, []any{in.InstallationID, in.Enabled}, func(v protocol.PluginInstallation) string { return v.ID })
}

func (s *Handler) packageInput(ctx context.Context, in protocol.PackageSource) (plugins.PackageInput, error) {
	digest, err := parseReleaseDigest(in.SHA256)
	if err != nil {
		return plugins.PackageInput{}, err
	}
	input := plugins.PackageInput{Source: plugin.PackageSource{CatalogID: in.CatalogID, EntryID: in.EntryID, Ref: in.Ref, SHA256: digest}}
	if in.Kind == protocol.PackageUpload {
		content, err := readStagedContent(ctx, s.content, in.Ref)
		if errors.Is(err, ErrContentGone) {
			return input, protocol.ErrContentGone
		}
		if err != nil {
			return input, err
		}
		if content.Purpose != "package" || content.SHA256 != in.SHA256 {
			return input, protocol.ErrPackageInvalid
		}
		input.Archive = content.Data
	}
	return input, nil
}

func (o atomicOutcome) installation() operation.Reply[plugins.Inspection] {
	return atomicReply(o.complete, func(inspection plugins.Inspection) ([]byte, error) {
		value, err := presentInstallation(inspection)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(o.method, value)
	})
}

func (o atomicOutcome) installationError(err error) error {
	method := o.method.Meta.Name
	switch {
	case errors.Is(err, plugin.ErrVersionConflict):
		err = protocol.ErrVersionConflict
	case method == PluginsStage && errors.Is(err, protocol.ErrContentGone):
		err = protocol.ErrPackageInvalid
	case errors.Is(err, plugin.ErrGrantRequired):
		if method == PluginsConfigure {
			err = protocol.ErrConfigInvalid
		} else {
			err = protocol.ErrGrantRequired
		}
	case errors.Is(err, plugin.ErrDependencyInUse):
		err = protocol.ErrDependencyInUse
	case errors.Is(err, plugins.ErrDependencyMissing):
		if method == PluginsConfigure {
			err = protocol.ErrConfigInvalid
		} else {
			err = protocol.ErrDependencyMissing
		}
	case errors.Is(err, plugin.ErrUntrusted):
		err = protocol.ErrSourceUntrusted
	case errors.Is(err, plugin.ErrIsolation):
		err = protocol.ErrIsolationUnavailable
	case errors.Is(err, plugin.ErrPackage):
		err = packageProblem(err)
	case errors.Is(err, plugin.ErrNotFound):
		err = protocol.ErrNotFound
	case errors.Is(err, plugin.ErrInUse):
		if method == PluginsSelect || method == PluginsSetEnablement {
			err = protocol.NewFailure(protocol.ErrReleaseUnavailable, "the current release is still required by active work", err)
		} else {
			err = protocol.ErrPluginInUse
		}
	case errors.Is(err, plugin.ErrStale), errors.Is(err, plugin.ErrUnavailable), errors.Is(err, plugin.ErrDisabled):
		switch method {
		case PluginsConfigure, PluginsSetManagement, PluginsSetReleaseTracking:
			err = protocol.ErrSourceChanged
		case PluginsSetEnablement, PluginsSelect:
			err = protocol.ErrReleaseUnavailable
		case PluginsInstall:
			err = protocol.ErrPackageInvalid
		default:
			err = protocol.ErrVersionConflict
		}
	case errors.Is(err, plugin.ErrInvalid):
		switch method {
		case PluginsConfigure, PluginsSetEnablement:
			err = protocol.ErrConfigInvalid
		case PluginsStage, PluginsInstall:
			err = packageProblem(err)
		case PluginsSelect:
			err = protocol.ErrContractInvalid
		default:
			err = protocol.InvalidParameters(err)
		}
	}
	return err
}

// packageProblem tells the author why the package was refused. The categories
// in front of the reason only repeat the code.
func packageProblem(err error) error {
	reason := rundomain.Diagnostic(err)
	for _, category := range []error{plugin.ErrPackage, plugin.ErrInvalid, distribution.ErrIntegrity, frame.ErrInvalid} {
		reason = strings.TrimLeft(strings.TrimPrefix(reason, category.Error()), ": \n")
	}
	return protocol.NewFailure(protocol.ErrPackageInvalid, reason, err)
}

func (s *Handler) commitPluginInstall(ctx context.Context, in protocol.InstallPluginRequest, o atomicOutcome) error {
	input, err := s.packageInput(ctx, in.Source)
	if err == nil {
		err = s.plugins.Install(ctx, plugins.InstallRequest{PackageInput: input, RequireIsolation: in.Isolated != nil && *in.Isolated}, o.installation())
	}
	return o.installationError(err)
}

func (s *Handler) commitPluginStage(ctx context.Context, in protocol.StagePluginRequest, o atomicOutcome) error {
	id, err := parseInstallationID(in.InstallationID)
	if err != nil {
		return err
	}
	input, err := s.packageInput(ctx, in.Source)
	if err == nil {
		err = s.plugins.Stage(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, input, o.installation())
	}
	return o.installationError(err)
}

func (s *Handler) commitPluginSelection(ctx context.Context, in protocol.SelectPluginRequest, o atomicOutcome) error {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err == nil {
		err = s.plugins.Select(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, digest, o.installation())
	}
	return o.installationError(err)
}

func (s *Handler) commitPluginManagement(ctx context.Context, in protocol.SetPluginManagementRequest, o atomicOutcome) error {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return err
	}
	return o.installationError(s.plugins.SetManagement(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, digest, plugin.Management(in.Management), o.installation()))
}

func (s *Handler) commitPluginReleaseTracking(ctx context.Context, in protocol.SetPluginReleaseTrackingRequest, o atomicOutcome) error {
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
	return o.installationError(s.plugins.SetReleaseTracking(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, digest, catalog, o.installation()))
}

func (s *Handler) commitPluginEnablement(ctx context.Context, in protocol.SetPluginEnablementRequest, o atomicOutcome) error {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err == nil {
		err = s.plugins.SetEnablement(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, digest, in.Enabled, o.installation())
	}
	return o.installationError(err)
}

func (s *Handler) commitPluginUninstall(ctx context.Context, in protocol.UninstallPluginRequest, o atomicOutcome) error {
	id, err := parseInstallationID(in.InstallationID)
	if err != nil {
		return err
	}
	reply := atomicReply(o.complete, func(struct{}) ([]byte, error) {
		return encodeAtomicResult(o.method, &protocol.Removed{ID: in.InstallationID, RemovedAt: time.Now().UTC()})
	})
	return o.installationError(s.plugins.Uninstall(ctx, plugins.InstallationTarget{ID: id, Version: in.Version}, reply))
}
