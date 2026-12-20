package plugins

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	ErrUnknownOperation = errors.New("plugin: unknown operation")
	ErrDelivery         = errors.New("plugin: method delivery mismatch")
	ErrTarget           = errors.New("plugin: invalid target")
)
var ErrAudienceForbidden = errors.New("plugin operation requires a trusted host")

// Discovery and invocation use the same authorization boundary. Some
// contracts contain both public operations and host-owned effects.
func HostOperation(reference string, method frame.Method) bool {
	if method.Target() == extension.ScopeCall {
		return true
	}
	switch reference {
	case runmaintenance.Reference, mcpconnector.Reference, skilllearning.Reference, hookprovider.Reference,
		extension.ModelProviderContract, planworkflow.Reference, goalworkflow.Reference, codemode.Reference,
		pluginsdk.CompactionReference, pluginsdk.SessionMarkdownReference, pluginsdk.SessionTitleReference, pluginsdk.FeedbackReference,
		"flame.web.v1":
		return true
	case "memory":
		return method.Name() == "flame.memory/context.v1"
	case "flame.sandbox.v1":
		return method.Name() == "flame.sandbox/execute.v1"
	}
	return false
}

func (c *Coordinator) Contract(ctx context.Context, source plugin.ContributionSource) (*plugincontract.Capability, error) {
	release, err := c.Release(ctx, plugin.Dependency{InstallationID: source.Installation, Digest: source.Release})
	if errors.Is(err, plugin.ErrNotFound) {
		return nil, plugin.ErrStale
	}
	if err != nil {
		return nil, err
	}
	_, contract, err := source.Match(release)
	return contract, err
}

type CallRequest struct {
	Installation identity.InstallationID
	Digest       framevalue.Digest
	Contribution plugin.ContributionID
	Contract     *plugincontract.Capability
	Method       string
	Input        framevalue.JSON
	Target       framecall.Target
}

type Delivery uint8

const (
	Unary Delivery = iota + 1
	Streaming
)

type Call interface {
	Kind() frame.MethodKind
	// Open performs durable command admission before any stream acknowledgement.
	Open(context.Context) (OpenedCall, error)
}

// Dispatched identifies the one invocation that owns external execution.
// Re-observing a durable route can only read the original receipt.
type OpenedCall struct {
	Invoke     Invocation
	Dispatched bool
}

type Invocation func(frame.Send[framevalue.JSON]) (framevalue.JSON, error)

// A retained release can describe an earlier contract. Only an active source
// can still publish new invalidations for that contract.
func (c *Coordinator) CheckActive(ctx context.Context, source plugin.ContributionSource) error {
	snapshot, err := c.installationSnapshot(ctx, source.Installation)
	if err != nil {
		return err
	}
	_, err = source.Active(snapshot)
	return err
}
