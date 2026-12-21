package pluginbrowser

import (
	"context"
	"errors"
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
	Authority           framebrowser.Authority
	Realm               framehost.RealmID
	Credential          string
	ControlEndpoint     string
	MaximumMessageBytes int
	ProofCapacity       int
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
	OperationID  string
	ParentUseID  string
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
	Acquire(context.Context, ComponentRequest) (framebrowser.UseGrant, error)
	Seal(context.Context, framehost.RealmID) (int, error)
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
func (c Credentials) Preparation() (string, bool) { return strings.CutPrefix(c.Use, "plan.") }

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
	// Effective is derived by validating the entire chain of live grants.
	Effective     ComponentContext
	TaskCatalog   bool
	ContextDigest string
	Contribution  plugin.ContributionID
	Grant         framebrowser.UseGrant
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
