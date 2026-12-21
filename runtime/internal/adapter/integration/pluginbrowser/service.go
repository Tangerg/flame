package pluginbrowser

import (
	"context"
	"crypto/subtle"
	"errors"
	"maps"
	"math"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/frame/sdk/go"
	framebrowser "github.com/Tangerg/frame/sdk/go/browser"
	framehost "github.com/Tangerg/frame/sdk/go/host"
	"github.com/Tangerg/scope/httpguard"
)

type Config struct {
	Publish             invalidation.Publish
	Bridge              *framebrowser.Bridge
	Registry            *plugins.Registry
	ControlEndpoint     string
	ProofCapacity       int
	PreparationCapacity int
}

type Service struct {
	config   Config
	contract framehost.ContractRef
	// Frame owns liveness. Keep only the Flame context attached to each original grant.
	mu         sync.Mutex
	bindings   map[string]pluginbrowser.Binding
	protection map[obligation]struct{}
}

func New(config Config) (*Service, error) {
	if config.Publish == nil || config.Bridge == nil || config.Registry == nil || config.ProofCapacity < 1 || config.PreparationCapacity < 1 {
		return nil, errors.New("plugin browser: bridge, registry, invalidations and explicit transport budgets are required")
	}
	if !validControlEndpoint(config.ControlEndpoint) {
		return nil, errors.New("plugin browser: control endpoint must be an HTTP URL or an absolute same-origin path")
	}
	contract, err := plugins.ComponentContract()
	if err != nil {
		return nil, err
	}
	return &Service{config: config, contract: contract.Ref(), bindings: make(map[string]pluginbrowser.Binding)}, nil
}

func validControlEndpoint(raw string) bool {
	if strings.ContainsAny(raw, "?#") {
		return false
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		_, err := url.Parse(raw)
		return err == nil
	}
	endpoint, err := httpguard.ParseEndpoint(raw)
	return err == nil && endpoint.URL().Path != ""
}

func (s *Service) Open(ctx context.Context, request pluginbrowser.OpenRequest) (pluginbrowser.Session, error) {
	var credentials framebrowser.Credentials
	var err error
	if request.Resume != nil {
		credentials, err = s.config.Bridge.ResumeRealm(ctx, *request.Resume, request.ResumeToken)
	} else {
		credentials, err = s.config.Bridge.OpenRealm(ctx, request.OperationID, request.ResumeToken)
	}
	if err != nil {
		if errors.Is(err, framehost.ErrFenced) || errors.Is(err, frame.ErrInvalid) || errors.Is(err, frame.ErrConflict) {
			return pluginbrowser.Session{}, pluginbrowser.ErrRealm
		}
		return pluginbrowser.Session{}, consumerError(err)
	}
	if credentials.MaxMessageBytes < 1 || credentials.MaxMessageBytes > math.MaxInt {
		return pluginbrowser.Session{}, frame.ErrInvalid
	}
	s.changed()
	return pluginbrowser.Session{Authority: credentials.Authority, Realm: credentials.Realm, Credential: credentials.Token, ControlEndpoint: s.config.ControlEndpoint, MaximumMessageBytes: int(credentials.MaxMessageBytes), ProofCapacity: s.config.ProofCapacity, PreparationCapacity: s.config.PreparationCapacity, ComponentContract: s.contract}, nil
}

func (s *Service) Authenticate(ctx context.Context, realm framehost.RealmID) error {
	credentials := pluginbrowser.FromContext(ctx)
	if credentials.Realm == "" || credentials.Use != "" {
		return pluginbrowser.ErrRealm
	}
	// Poll authenticates cleanup-only Realms even after Frame reclaimed a sealed session.
	poll, err := s.config.Bridge.Poll(ctx, credentials.Realm, framebrowser.PollRequest{})
	if errors.Is(err, framehost.ErrFenced) || err == nil && poll.Realm != realm {
		return pluginbrowser.ErrRealm
	}
	return consumerError(err)
}

func (s *Service) Acquire(ctx context.Context, request pluginbrowser.ComponentRequest) (framebrowser.UseGrant, error) {
	var empty framebrowser.UseGrant
	if request.ParentUseID != "" {
		parent, err := s.Use(ctx, request.ParentUseID)
		if err != nil || parent.Grant.Realm != request.Realm || !parent.Effective.Allows(request.Context) {
			return empty, pluginbrowser.ErrComponent
		}
	}
	plan, contribution, err := s.config.Registry.ComponentPlan(ctx, request.Realm, request.Installation, request.Digest, request.Component, request.Context.Scope)
	if err != nil {
		return empty, consumerError(err)
	}
	token := pluginbrowser.FromContext(ctx).Realm
	grant, err := s.config.Bridge.AcquirePlan(ctx, token, request.OperationID, plan, request.ParentUseID)
	if err != nil {
		return empty, consumerError(err)
	}
	if err := s.config.Bridge.ValidateUse(ctx, token, grant); err != nil {
		return empty, consumerError(err)
	}
	s.mu.Lock()
	s.bindings[grant.ID] = pluginbrowser.Binding{ComponentRequest: request, Contribution: contribution, Grant: grant}
	s.mu.Unlock()
	s.changed()
	return grant, nil
}

func (s *Service) Use(ctx context.Context, id string) (pluginbrowser.Binding, error) {
	token := pluginbrowser.FromContext(ctx).Realm
	var binding pluginbrowser.Binding
	var lineage []string
	for id != "" {
		s.mu.Lock()
		current, found := s.bindings[id]
		s.mu.Unlock()
		if !found || token == "" {
			return pluginbrowser.Binding{}, plugin.ErrStale
		}
		if err := s.config.Bridge.ValidateUse(ctx, token, current.Grant); err != nil {
			return pluginbrowser.Binding{}, consumerError(err)
		}
		if binding.Grant.ID == "" {
			binding = current
		} else if current.Realm != binding.Realm || !current.Context.Allows(binding.Effective) {
			return pluginbrowser.Binding{}, plugin.ErrStale
		}
		lineage = append(lineage, current.Installation.String(), current.Digest.String(), current.Component.String())
		binding.Effective = current.Context
		id = current.ParentUseID
	}
	if binding.Grant.ID == "" {
		return pluginbrowser.Binding{}, plugin.ErrStale
	}
	// A document and its grants are replaceable. A different parent,
	// file, workspace, history or tool result cannot inherit their receipts.
	target := binding.Effective
	binding.ContextDigest = identity.DigestStrings(append(lineage, string(target.Scope), target.WorkspaceID, target.SessionID, target.HistoryID, target.ItemID, target.Path, target.Version)...).String()
	return binding, nil
}

// A module must be loaded before ready, when no Use exists. Only Frame's
// current pending plan may authorize that exact entry during preparation.
func (s *Service) AuthorizeModule(ctx context.Context, asset pluginbrowser.Asset) error {
	credentials := pluginbrowser.FromContext(ctx)
	token, ok := credentials.Preparation()
	if !ok || token == "" || credentials.Realm == "" {
		return plugin.ErrAssetForbidden
	}
	poll, err := s.config.Bridge.Poll(ctx, credentials.Realm, framebrowser.PollRequest{})
	if errors.Is(err, framehost.ErrFenced) {
		return plugin.ErrAssetForbidden
	}
	if err != nil {
		return consumerError(err)
	}
	for _, plan := range poll.Plans {
		source := plan.Unit.Source
		if source.InstallationID == asset.Installation.Host() && source.Release == asset.Digest && source.UnitID == plugins.ComponentUnit(asset.Component) && plan.Unit.Module.Path == asset.Path && subtle.ConstantTimeCompare([]byte(plan.ApprovalToken), []byte(token)) == 1 {
			return nil
		}
	}
	return plugin.ErrAssetForbidden
}

func (s *Service) Seal(ctx context.Context, realm framehost.RealmID) (int, error) {
	if err := s.config.Bridge.SealRealm(ctx, pluginbrowser.FromContext(ctx).Realm); err != nil {
		return 0, consumerError(err)
	}
	s.changed()
	rows, err := s.config.Bridge.Retained(ctx)
	if err != nil {
		return 0, err
	}
	outstanding := 0
	for _, row := range rows {
		if row.Realm == realm {
			outstanding++
		}
	}
	return outstanding, nil
}

func consumerError(err error) error {
	switch {
	case errors.Is(err, frame.ErrInvalid), errors.Is(err, frame.ErrContractMismatch):
		return errors.Join(pluginbrowser.ErrComponent, err)
	case errors.Is(err, framehost.ErrStaleBinding), errors.Is(err, framehost.ErrFenced), errors.Is(err, frame.ErrClosed):
		return errors.Join(plugin.ErrStale, err)
	case errors.Is(err, framehost.ErrUnavailable), errors.Is(err, frame.ErrCapacity):
		return errors.Join(pluginbrowser.ErrRecovery, err)
	default:
		return err
	}
}

var _ pluginbrowser.Service = (*Service)(nil)

func (s *Service) changed() {
	s.config.Publish.Notify(invalidation.Notice{Resource: invalidation.Components})
}

type obligation struct{ execution, use string }

// Control calls, including exit proofs, are owned by Frame. Compare its
// outstanding obligations after dispatch, without parsing or replaying the
// control body. This cache can only retire context and invalidate readers.
// Admission always calls Frame.ValidateUse.
func (s *Service) ObserveControl(ctx context.Context) error {
	changed, err := s.reconcile(ctx)
	if changed || err != nil {
		s.changed()
	}
	return err
}

func (s *Service) reconcile(ctx context.Context) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.config.Bridge.Retained(ctx)
	if err != nil {
		return false, err
	}
	next := make(map[obligation]struct{}, len(rows))
	for _, row := range rows {
		next[obligation{row.ExecutionID, row.UseID}] = struct{}{}
	}
	for id, b := range s.bindings {
		if _, ok := next[obligation{b.Grant.Execution.ID, id}]; !ok {
			delete(s.bindings, id)
		}
	}
	changed := !maps.Equal(s.protection, next)
	s.protection = next
	return changed, nil
}

func (s *Service) Retained(ctx context.Context) ([]pluginbrowser.Retention, error) {
	rows, err := s.config.Bridge.Retained(ctx)
	if err != nil {
		return nil, err
	}
	fences := make(map[framehost.RealmID][]framebrowser.ScopeRef)
	for _, row := range rows {
		if _, known := fences[row.Realm]; known {
			continue
		}
		credentials, err := s.config.Bridge.Credentials(row.Realm)
		if errors.Is(err, framehost.ErrUnavailable) {
			fences[row.Realm] = nil
			continue
		}
		if err != nil {
			return nil, err
		}
		poll, err := s.config.Bridge.Poll(ctx, credentials.Token, framebrowser.PollRequest{})
		if err != nil {
			return nil, err
		}
		fences[row.Realm] = poll.Fences
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	closing := make(map[string]bool)
	for _, row := range rows {
		if binding, ok := s.bindings[row.UseID]; ok && slices.Contains(fences[row.Realm], binding.Grant.ScopeRef) {
			closing[row.ExecutionID] = true
		}
	}
	result := make([]pluginbrowser.Retention, 0, len(rows))
	for _, row := range rows {
		result = append(result, pluginbrowser.Retention{Retention: row, Closing: closing[row.ExecutionID], Unconfirmed: fences[row.Realm] == nil})
	}
	return result, nil
}
