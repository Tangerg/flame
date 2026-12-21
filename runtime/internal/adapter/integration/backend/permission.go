package backend

import (
	"context"
	"errors"
	"fmt"
	"sync"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var errBindingNotAccepted = fmt.Errorf("backend: original binding has no accepted owner: %w", framehost.ErrUnavailable)

type catalogBindings interface {
	AcceptedBinding(context.Context, framevalue.Digest) (framehost.BindingSnapshot, bool, error)
	RetainedBindingsForUnits(context.Context, []frame.UnitRef) ([]framehost.BindingSnapshot, error)
}

type CatalogPermission struct {
	admission framehost.Admission
	bindings  catalogBindings
	mu        sync.Mutex
	scope     framehost.ScopeGrant
}

func NewCatalogPermission(admission framehost.Admission, bindings catalogBindings) (*CatalogPermission, error) {
	if !admission.Valid() || bindings == nil {
		return nil, errors.New("backend: catalog permission requires admission and original binding owners")
	}
	return &CatalogPermission{admission: admission, bindings: bindings}, nil
}

func (p *CatalogPermission) grant(ctx context.Context) (framehost.ScopeGrant, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.scope.ID() == "" {
		grant, err := p.admission.OpenScope(ctx, "flame.backend.catalog")
		if err != nil {
			return framehost.ScopeGrant{}, err
		}
		p.scope = grant
	}
	return p.scope, p.admission.ValidateScope(p.scope)
}

func (p *CatalogPermission) Read(ctx context.Context, recordID string, grant framehost.ScopeGrant) (framehost.BindingSnapshot, error) {
	p.mu.Lock()
	accepted := p.scope.ID() != "" && grant == p.scope
	p.mu.Unlock()
	if !accepted {
		return framehost.BindingSnapshot{}, framehost.ErrFenced
	}
	if err := p.admission.CheckAdmitted(ctx); err != nil {
		return framehost.BindingSnapshot{}, err
	}
	if err := p.admission.ValidateScope(grant); err != nil {
		return framehost.BindingSnapshot{}, err
	}
	digest, err := framevalue.ParseDigest(recordID)
	if err != nil {
		return framehost.BindingSnapshot{}, err
	}
	binding, found, err := p.bindings.AcceptedBinding(ctx, digest)
	if err != nil {
		return framehost.BindingSnapshot{}, err
	}
	if !found {
		return framehost.BindingSnapshot{}, errBindingNotAccepted
	}
	return binding, nil
}
