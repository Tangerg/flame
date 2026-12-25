package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framebrowser "github.com/Tangerg/frame/runtime/browser"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
)

func (s *Handler) openRealm(ctx context.Context, in protocol.OpenRealmRequest) (*protocol.RealmOpened, error) {
	var resume *framehost.RealmID
	if in.ResumeRealmID != "" {
		resume = new(framehost.RealmID(in.ResumeRealmID))
	}
	value, err := s.pluginBrowser.Open(ctx, pluginbrowser.OpenRequest{OperationID: operation.Identity(ctx), ResumeToken: in.ResumeToken, Resume: resume})
	if err != nil {
		return nil, browserError(err)
	}
	return &protocol.RealmOpened{Credential: value.Credential, Realm: protocol.Realm{
		ID: protocol.PluginBrowserRealmID(value.Realm), Protocol: framebrowser.Protocol,
		ControlEndpoint: value.ControlEndpoint, MaximumMessageBytes: value.MaximumMessageBytes, PreparationCapacity: value.PreparationCapacity,
		ComponentContract: wireBrowserContract(value.ComponentContract),
	}}, nil
}

func (s *Handler) acquireComponent(ctx context.Context, in protocol.AcquireComponentRequest) (*protocol.Use, error) {
	installation, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return nil, err
	}
	component, err := plugin.ParseContributionID(in.ComponentID)
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	var parent *pluginbrowser.Binding
	if in.ParentUseID != "" {
		binding, err := s.componentUse(ctx, in.ParentUseID)
		if err != nil {
			return nil, browserError(err)
		}
		parent = &binding
	}
	target := pluginbrowser.ComponentContext(in.Context)
	if err := s.verifyComponentContext(ctx, in.InstallationID, target); err != nil {
		return nil, err
	}
	value, err := s.pluginBrowser.Acquire(ctx, pluginbrowser.ComponentRequest{
		Command: framebrowser.CommandID(in.Command), Realm: framehost.RealmID(in.RealmID),
		Installation: installation, Digest: digest, Component: component, Context: target}, parent)
	if err != nil {
		return nil, browserError(err)
	}
	return &protocol.Use{Context: protocol.ComponentContext(value.Effective), Acquired: wireAcquiredUse(value.Acquired)}, nil
}

func (s *Handler) verifyComponentContext(ctx context.Context, installation string, target pluginbrowser.ComponentContext) error {
	switch target.Scope {
	case extension.ComponentScopeClient:
		if target.ClientID != "" {
			return nil
		}
	case extension.ComponentScopeInstallation:
		if target.InstallationID == installation {
			return nil
		}
	case extension.ComponentScopeWorkspace:
		if _, err := s.workspaceDiscovery.Require(ctx, target.WorkspaceID); err == nil {
			return nil
		}
	case extension.ComponentScopeFile:
		root, err := s.fileRoot(ctx, target.WorkspaceID, target.Path)
		if err == nil && target.Version != "" {
			_, err = s.workspaceFiles.Read(ctx, root, workspace.FileReadPlan{Path: target.Path, Version: target.Version, Mode: workspace.VerifyFile})
			if s.verifyFileRead(ctx, target.WorkspaceID, err) == nil {
				return nil
			}
		}
	case extension.ComponentScopeSession:
		id, err := sessionParameter(target.SessionID)
		if err != nil {
			return protocol.ErrComponentInvalid
		}
		session, err := s.sessions.Info(ctx, id)
		if err == nil && session.HistoryID == target.HistoryID {
			return nil
		}
	case extension.ComponentScopeToolResult:
		row, err := s.readItem(ctx, protocol.GetItemRequest{SessionKey: protocol.SessionKey{SessionID: target.SessionID, HistoryID: target.HistoryID}, ItemID: target.ItemID})
		if err == nil {
			if call, ok := row.ToolCall(); ok && !call.FinishedAt.IsZero() {
				return nil
			}
		}
	}
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return protocol.ErrComponentInvalid
}

func (s *Handler) sealRealm(ctx context.Context, in protocol.SealRealmRequest) (*protocol.RealmClosure, error) {
	end := s.pluginBrowser.Seal
	if in.DocumentDestroyed {
		end = s.pluginBrowser.DocumentDestroyed
	}
	outstanding, err := end(ctx, framehost.RealmID(in.RealmID))
	if err != nil {
		return nil, browserError(err)
	}
	return &protocol.RealmClosure{RealmID: in.RealmID, Sealed: true, Outstanding: outstanding}, nil
}

func browserError(err error) error {
	switch {
	case errors.Is(err, pluginbrowser.ErrRealm):
		return protocol.ErrRealmInvalid
	case errors.Is(err, pluginbrowser.ErrComponent), errors.Is(err, plugin.ErrInvalid), errors.Is(err, plugin.ErrNotFound):
		return protocol.ErrComponentInvalid
	case errors.Is(err, pluginbrowser.ErrRecovery):
		return protocol.ErrRecoveryRequired
	case errors.Is(err, plugin.ErrStale), errors.Is(err, plugin.ErrDisabled), errors.Is(err, plugin.ErrUnavailable):
		return protocol.ErrBindingStale
	default:
		return err
	}
}

func wireBrowserContract(value frame.ContractRef) protocol.PluginBrowserContractRef {
	return protocol.PluginBrowserContractRef{
		Name: value.Name, Version: value.Version,
		Digest: protocol.PluginBrowserDigest(value.Digest.String()),
		Kind:   protocol.PluginBrowserContractKind(value.Kind),
		Mode:   protocol.PluginBrowserContractMode(value.Mode),
	}
}

func wireAcquiredUse(value framebrowser.AcquiredUse) protocol.PluginBrowserAcquiredUse {
	return protocol.PluginBrowserAcquiredUse{ID: value.ID, Owner: protocol.PluginBrowserExitScope(value.Owner), Objects: value.Objects}
}

func (s *Handler) ListRetention(ctx context.Context, in protocol.ListRetentionRequest) (*protocol.Page[protocol.Retention], error) {
	retained, err := s.pluginBrowser.Retained(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]protocol.Retention, 0, len(retained))
	for _, item := range retained {
		realm := protocol.PluginBrowserRealmID(item.Realm)
		if in.RealmID != "" && in.RealmID != realm {
			continue
		}
		matched := in.InstallationID == ""
		releases := make([]protocol.ReleaseID, 0, len(item.Releases))
		for _, release := range item.Releases {
			ref := protocol.ReleaseID{InstallationID: release.InstallationID.String(), Release: release.Release.String()}
			releases = append(releases, ref)
			matched = matched || ref.InstallationID == in.InstallationID
		}
		if !matched {
			continue
		}
		status := protocol.RetentionActive
		if item.Closing {
			status = protocol.RetentionClosing
		}
		if item.Unconfirmed {
			status = protocol.RetentionUnconfirmed
		}
		items = append(items, protocol.Retention{RealmID: realm, ExecutionID: item.ExecutionID, UseID: item.UseID, Releases: releases, Status: status})
	}
	return catalogPage(ctx, s, items, PluginsRetention, in.PageQuery, []string{in.InstallationID, string(in.RealmID)}, func(v protocol.Retention) string {
		return string(v.RealmID) + "\x00" + v.ExecutionID + "\x00" + v.UseID
	})
}
