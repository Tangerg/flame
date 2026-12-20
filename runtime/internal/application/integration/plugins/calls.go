package plugins

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	"github.com/Tangerg/frame/sdk/go"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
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

type ContributionSource struct {
	Installation   identity.InstallationID
	Release        framevalue.Digest
	Contribution   plugin.ContributionID
	Contract       string
	ContractDigest framevalue.Digest
}

func (s ContributionSource) match(release plugin.Release) (plugin.Contribution, *plugincontract.Capability, error) {
	if release.Digest() != s.Release {
		return plugin.Contribution{}, nil, plugin.ErrStale
	}
	declared, found := release.Contribution(s.Contribution)
	if !found || declared.Contract.Digest() != s.ContractDigest {
		return plugin.Contribution{}, nil, plugin.ErrStale
	}
	contract, err := plugincontract.ParseCapability(declared.Contract.Bytes())
	if err != nil {
		return plugin.Contribution{}, nil, err
	}
	if contract.Config().Reference != s.Contract {
		return plugin.Contribution{}, nil, plugin.ErrStale
	}
	return declared, contract, nil
}

func (c *Coordinator) Contract(ctx context.Context, source ContributionSource) (*plugincontract.Capability, error) {
	release, err := c.Release(ctx, plugin.Dependency{InstallationID: source.Installation, Digest: source.Release})
	if errors.Is(err, plugin.ErrNotFound) {
		return nil, plugin.ErrStale
	}
	if err != nil {
		return nil, err
	}
	_, contract, err := source.match(release)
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
	// Invoke returns the terminal result after releasing the backend. Only streaming calls accept a chunk sender.
	Invoke(context.Context, frame.Send[framevalue.JSON]) (framevalue.JSON, error)
}
