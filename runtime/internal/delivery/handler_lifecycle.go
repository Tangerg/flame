package delivery

import (
	"context"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	StreamHeartbeat = 15 * time.Second
	MaxStreams      = 128
)

func (e *Endpoint) RuntimeInfo() protocol.RuntimeInfo {
	return protocol.RuntimeInfo{Product: "flame", Revision: protocol.Version, Build: e.target.server.Build}
}

func (registry *Registry) discover(s *handler, ctx context.Context, _ struct{}) (*protocol.DiscoverResponse, error) {
	actor, err := callerActor(ctx)
	if err != nil {
		return nil, err
	}
	access := protocol.WorkspaceAccess{Mode: protocol.AccessHostOwner, Roots: []protocol.Root{}}
	if root := s.WorkspaceDiscovery.DefaultRoot(ctx); !root.Empty() {
		access.DefaultWorkspaceID = root.ID()
	}
	features := s.featureKeys()
	if grant := operation.GrantFrom(ctx); grant != nil {
		access.Mode = protocol.AccessRoots
		for root := range grant.Roots() {
			access.Roots = append(access.Roots, protocol.Root{ID: root.ID(), Label: filepath.Base(root.Path())})
		}
		features = []string{}
	}
	if b, ok := operation.ComponentFrom(ctx); ok && b.Effective.WorkspaceID != "" {
		root, err := s.WorkspaceDiscovery.Require(ctx, b.Effective.WorkspaceID)
		if err != nil {
			return nil, protocol.ErrWorkspaceUnavailable
		}
		access = protocol.WorkspaceAccess{Mode: protocol.AccessRoots, Roots: []protocol.Root{{ID: root.ID(), Label: filepath.Base(root.Path())}}}
		if b.Effective.Scope == extension.ComponentScopeFile {
			features = []string{}
		}
	}
	methods := make([]string, 0, len(registry.names))
	for _, name := range registry.names {
		meta := registry.byName[name].Meta
		if meta.serves(ctx) && meta.available(features) {
			methods = append(methods, name.String())
		}
	}
	store := s.Store.StoreIdentity()
	return &protocol.DiscoverResponse{
		Actor:           actor,
		WorkspaceAccess: access,
		DefaultModel:    presentSessionModel(s.Sessions.DefaultModelSelection()),
		ServerTime:      time.Now().UTC(), Revision: protocol.Version, ServerInfo: s.server,
		ServerCapabilities: protocol.ServerCapabilities{Store: protocol.Store{ID: store.ID, Generation: store.Generation},
			Scope: store.Scope(ctx), Features: features, Methods: methods, Limits: RuntimeLimits(),
		},
	}, nil
}

func (m MethodMeta) available(features []string) bool {
	for _, rule := range m.CapabilityRules {
		if len(rule.When) == 0 && len(missingFeatures(features, rule.Requires)) > 0 {
			return false
		}
	}
	return true
}

func callerActor(ctx context.Context) (protocol.Actor, error) {
	if operation.GrantFrom(ctx) != nil {
		return protocol.Actor{Kind: protocol.ActorOwner, ID: "reader"}, nil
	}
	if a, ok := operation.ActorFrom(ctx); ok {
		actor := protocol.Actor{Kind: protocol.ActorBackend, ID: a.InstallationID().String()}
		if name, contract, digest := a.Source(); name != "" {
			actor.Source = &protocol.Source{InstallationID: a.InstallationID().String(), Release: a.Release().String(), ContributionID: name, Contract: contract, ContractDigest: digest}
		}
		return actor, nil
	}
	if b, ok := operation.ComponentFrom(ctx); ok {
		component, err := plugins.ComponentContract()
		if err != nil {
			return protocol.Actor{}, err
		}
		ref := component.Ref()
		return protocol.Actor{Kind: protocol.ActorComponent, ID: b.Component.String(), ContextDigest: b.ContextDigest, Source: &protocol.Source{
			InstallationID: b.Installation.String(), Release: b.Digest.String(), ContributionID: b.Component.String(), Contract: ref.Name, ContractDigest: ref.Digest.String(),
		}}, nil
	}
	return ownerActor(), nil
}

func RuntimeLimits() protocol.RuntimeLimits {
	return protocol.RuntimeLimits{
		RequestBytes: MaxRPCBodyBytes, ResponseBytes: protocol.MaximumMessageBytes, FrameBytes: protocol.MaximumMessageBytes,
		PageSize: pagination.MaximumPageSize, WindowBytes: maxInlineWindowBytes, BatchSize: protocol.MaxAnswerBatch,
		WaitMs: protocol.MaxCommandWaitMs, HeartbeatMs: StreamHeartbeat.Milliseconds(), ReceiptMs: operation.ReplayRetention.Milliseconds(),
		DraftMs: draftLifetime.Milliseconds(), StagingMs: operation.StagingLifetime.Milliseconds(), UploadBytes: uploadLimits(),
		ArchiveBytes: strconv.Itoa(protocol.MaximumArchiveBytes), MaxStreams: MaxStreams,
	}
}
