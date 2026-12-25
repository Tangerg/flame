package pluginbrowser

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	framebrowser "github.com/Tangerg/frame/runtime/browser"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type Session struct {
	Realm               framehost.RealmID
	Credential          string
	ControlEndpoint     string
	MaximumMessageBytes int
	PreparationCapacity int
	ComponentContract   frame.ContractRef
}

type OpenRequest struct {
	OperationID string
	ResumeToken string
	Resume      *framehost.RealmID
}

type ComponentRequest struct {
	Context      ComponentContext
	Command      framebrowser.CommandID
	Realm        framehost.RealmID
	Installation identity.InstallationID
	Digest       framevalue.Digest
	Component    plugin.ContributionID
}

type Service interface {
	Retained(context.Context) ([]Retention, error)
	Authenticate(context.Context, framehost.RealmID) error
	Use(context.Context, string) (Binding, error)
	AuthorizeModule(context.Context, Asset) error
	Open(context.Context, OpenRequest) (Session, error)
	Acquire(context.Context, ComponentRequest, *Binding) (Binding, error)
	Seal(context.Context, framehost.RealmID) (int, error)
	DocumentDestroyed(context.Context, framehost.RealmID) (int, error)
}

var (
	ErrRealm     = errors.New("browser: invalid realm credential")
	ErrComponent = errors.New("browser: invalid component context")
	ErrRecovery  = errors.New("browser: control operation requires recovery")
)

type Credentials struct {
	Realm string
	Use   string
}

type credentialsKey struct{}

func WithCredentials(ctx context.Context, credentials Credentials) context.Context {
	return context.WithValue(ctx, credentialsKey{}, credentials)
}
func FromContext(ctx context.Context) Credentials {
	value, _ := ctx.Value(credentialsKey{}).(Credentials)
	return value
}

// Preparation names the execution a module is loaded for, before any Use of it exists.
func (c Credentials) Preparation() (executionID string, preparing bool) {
	return strings.CutPrefix(c.Use, "plan.")
}

type ComponentContext struct {
	Scope                                                                              extension.ComponentScope
	ClientID, WorkspaceID, SessionID, HistoryID, Path, Version, ItemID, InstallationID string
}

func (parent ComponentContext) Allows(child ComponentContext) bool {
	// A reader cannot delegate to an export with a wider surface.
	return parent == child || parent.Scope != extension.ComponentScopeFile && child.Scope == extension.ComponentScopeInstallation
}

type Binding struct {
	ComponentRequest
	// Captures are immutable. Every request still needs Frame to admit the Use.
	Effective     ComponentContext
	Resources     []extension.ComponentResource
	ContextDigest string
	Contribution  plugin.ContributionID
	Acquired      framebrowser.AcquiredUse
}

func (b Binding) Has(resource extension.ComponentResource) bool {
	return slices.Contains(b.Resources, resource)
}

// Bind the capture once against the parent's effective authority. An
// installation-scoped export is presented in its caller's context. Other
// children can only narrow the resources granted to that context.
func (r ComponentRequest) Bind(declaration plugin.ClientComponent, parent *Binding) (Binding, error) {
	b := Binding{ComponentRequest: r, Effective: r.Context, Contribution: declaration.Contribution, Resources: slices.Clone(declaration.Resources)}
	var lineage string
	if parent != nil {
		if parent.Realm != r.Realm || !parent.Effective.Allows(r.Context) {
			return Binding{}, ErrComponent
		}
		b.Effective = parent.Effective
		lineage = parent.ContextDigest
		if r.Context.Scope == extension.ComponentScopeInstallation {
			b.Resources = slices.Clone(parent.Resources)
		} else {
			b.Resources = slices.DeleteFunc(b.Resources, func(resource extension.ComponentResource) bool {
				return !parent.Has(resource)
			})
		}
	}
	// A document and its Uses are replaceable. A different parent, file,
	// workspace, history or tool result cannot inherit their receipts.
	target := b.Effective
	b.ContextDigest = identity.DigestStrings(lineage, r.Installation.String(), r.Digest.String(), r.Component.String(),
		string(target.Scope), target.WorkspaceID, target.SessionID, target.HistoryID, target.ItemID, target.Path, target.Version).String()
	return b, nil
}

type Retention struct {
	framebrowser.Retention
	Closing, Unconfirmed bool
}

type Asset struct {
	Installation identity.InstallationID
	Digest       framevalue.Digest
	Component    plugin.ContributionID
	Path         string
}
