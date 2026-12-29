package pluginbrowser

import (
	"context"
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
	framebrowser "github.com/Tangerg/frame/runtime/browser"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/httpguard"
	"github.com/samber/lo"
)

type Config struct {
	Publish             invalidation.Publish
	Bridge              *framebrowser.Bridge
	Registry            *plugins.Registry
	ControlEndpoint     string
	PreparationCapacity int
}

type Service struct {
	config     Config
	contract   frame.ContractRef
	mu         sync.Mutex
	bindings   map[string]pluginbrowser.Binding
	protection map[framebrowser.ExitScope]struct{}
}

func New(config Config) (*Service, error) {
	if config.Publish == nil || config.Bridge == nil || config.Registry == nil || config.PreparationCapacity < 1 {
		return nil, errors.New("plugin browser: bridge, registry, invalidations and explicit transport budgets are required")
	}
	if !validControlEndpoint(config.ControlEndpoint) {
		return nil, errors.New("plugin browser: control endpoint must be an HTTP URL or an absolute same-origin path")
	}
	contract, err := plugins.ComponentContract()
	if err != nil {
		return nil, err
	}
	return &Service{
		config:   config,
		contract: contract.Ref(),
		bindings: make(map[string]pluginbrowser.Binding),
	}, nil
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
	return pluginbrowser.Session{Realm: credentials.Realm, Credential: credentials.Token, ControlEndpoint: s.config.ControlEndpoint, MaximumMessageBytes: int(credentials.MaxMessageBytes), PreparationCapacity: s.config.PreparationCapacity, ComponentContract: s.contract}, nil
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

func (s *Service) Acquire(ctx context.Context, request pluginbrowser.ComponentRequest, parent *pluginbrowser.Binding) (pluginbrowser.Binding, error) {
	var empty pluginbrowser.Binding
	plan, entry, err := s.config.Registry.ComponentPlan(ctx, request.Realm, request.Installation, request.Digest, request.Component, request.Context.Scope)
	if err != nil {
		return empty, consumerError(err)
	}
	binding, err := request.Bind(entry, parent)
	if err != nil {
		return empty, err
	}
	var owner framebrowser.ExitScope
	if parent != nil {
		owner = parent.Acquired.Scope()
	}
	binding.Acquired, err = s.config.Bridge.AcquirePlan(ctx, pluginbrowser.FromContext(ctx).Realm, request.Command, plan, owner)
	if err != nil {
		return empty, consumerError(err)
	}
	s.mu.Lock()
	s.bindings[binding.Acquired.ID] = binding
	s.mu.Unlock()
	s.changed()
	return binding, nil
}

// Use asks Frame to admit the Use again: a request made through it is work the
// Runtime does there, and only Frame knows whether the Use still serves.
func (s *Service) Use(ctx context.Context, id string) (pluginbrowser.Binding, error) {
	s.mu.Lock()
	binding, found := s.bindings[id]
	s.mu.Unlock()
	if !found {
		return pluginbrowser.Binding{}, plugin.ErrStale
	}
	if err := s.config.Bridge.Admit(ctx, pluginbrowser.FromContext(ctx).Realm, binding.Acquired.Scope()); err != nil {
		return pluginbrowser.Binding{}, consumerError(err)
	}
	binding.Resources = slices.Clone(binding.Resources)
	return binding, nil
}

// A module must be loaded before ready, when no Use exists. Only Frame's
// current pending plan may authorize that exact entry during preparation.
func (s *Service) AuthorizeModule(ctx context.Context, asset pluginbrowser.Asset) error {
	credentials := pluginbrowser.FromContext(ctx)
	execution, preparing := credentials.Preparation()
	if !preparing {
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
		sameRelease := source.InstallationID == asset.Installation.Host() && source.Release == asset.Digest
		sameModule := source.UnitID == plugins.ComponentUnit(asset.Component) && plan.Unit.Module.Path == asset.Path
		if plan.ExecutionID == execution && sameRelease && sameModule {
			return nil
		}
	}
	return plugin.ErrAssetForbidden
}

func (s *Service) Seal(ctx context.Context, realm framehost.RealmID) (int, error) {
	if err := s.config.Bridge.SealRealm(ctx, pluginbrowser.FromContext(ctx).Realm); err != nil {
		return 0, consumerError(err)
	}
	return s.outstanding(ctx, realm)
}

// DocumentDestroyed ends what the document still ran. A document that only seals
// its Realm has to prove every exit itself, and it is gone before it can.
func (s *Service) DocumentDestroyed(ctx context.Context, realm framehost.RealmID) (int, error) {
	if err := s.config.Bridge.DocumentDestroyed(ctx, realm); err != nil {
		return 0, consumerError(err)
	}
	return s.outstanding(ctx, realm)
}

// EndDocuments ends every document that still owes an exit.
func (s *Service) EndDocuments(ctx context.Context) error {
	rows, err := s.config.Bridge.Retained(ctx)
	if err != nil {
		return err
	}
	owing := make(map[framehost.RealmID]struct{}, len(rows))
	for _, row := range rows {
		owing[row.Realm] = struct{}{}
	}
	var failures []error
	for realm := range owing {
		failures = append(failures, s.config.Bridge.DocumentDestroyed(ctx, realm))
	}
	return errors.Join(failures...)
}

func (s *Service) outstanding(ctx context.Context, realm framehost.RealmID) (int, error) {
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

// Control calls, including exit proofs, are owned by Frame. Compare its
// outstanding exits after dispatch, without parsing or replaying the
// control body. This cache can only retire context and invalidate readers.
// Admission always asks Frame.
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
	next := make(map[framebrowser.ExitScope]struct{}, len(rows))
	for _, row := range rows {
		next[row.ExitScope] = struct{}{}
	}
	maps.DeleteFunc(s.bindings, func(_ string, binding pluginbrowser.Binding) bool {
		_, owed := next[binding.Acquired.Scope()]
		return !owed
	})
	changed := !maps.Equal(s.protection, next)
	s.protection = next
	return changed, nil
}

func (s *Service) Retained(ctx context.Context) ([]pluginbrowser.Retention, error) {
	rows, err := s.config.Bridge.Retained(ctx)
	if err != nil {
		return nil, err
	}
	fences := make(map[framehost.RealmID]map[framebrowser.ExitScope]struct{})
	for _, row := range rows {
		if _, known := fences[row.Realm]; known {
			continue
		}
		credentials, err := s.config.Bridge.Credentials(row.Realm)
		if errors.Is(err, framehost.ErrUnavailable) {
			// Outstanding proofs outlive the resident Realm. An unavailable
			// observation differs from an observed empty fence set.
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
		fences[row.Realm] = lo.Keyify(poll.Fences)
	}
	result := make([]pluginbrowser.Retention, 0, len(rows))
	for _, row := range rows {
		scopes := fences[row.Realm]
		_, closing := scopes[row.ExitScope]
		// The exit of an execution covers its Uses, so its fence names them all.
		_, covered := scopes[framebrowser.ExitScope{ExecutionID: row.ExecutionID}]
		result = append(result, pluginbrowser.Retention{
			Retention:   row,
			Closing:     closing || covered,
			Unconfirmed: scopes == nil,
		})
	}
	return result, nil
}
