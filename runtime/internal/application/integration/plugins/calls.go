package plugins

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	"github.com/Tangerg/frame/sdk/go"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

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
