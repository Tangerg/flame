package plugins

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	ErrUnknownOperation = errors.New("plugins: unknown operation")
	ErrDelivery         = errors.New("plugins: method delivery mismatch")
	ErrTarget           = errors.New("plugins: invalid target")
)
var ErrAudienceForbidden = errors.New("plugin operation requires a trusted host")

// Reservations are assembled from trusted host integrations, never installed
// descriptors. An empty method reserves every operation of that contract.
type Reservation struct {
	Contract string
	Method   string
}

type HostOperations struct {
	reserved map[Reservation]struct{}
}

func NewHostOperations(reservations ...Reservation) (*HostOperations, error) {
	reserved := make(map[Reservation]struct{}, len(reservations))
	for _, entry := range reservations {
		if entry.Contract == "" {
			return nil, errors.New("plugins: host reservation requires a contract")
		}
		if _, duplicate := reserved[entry]; duplicate {
			return nil, errors.New("plugins: duplicate host reservation")
		}
		reserved[entry] = struct{}{}
	}
	return &HostOperations{reserved: reserved}, nil
}

func (h *HostOperations) Reserved(reference, name string) bool {
	_, all := h.reserved[Reservation{Contract: reference}]
	_, one := h.reserved[Reservation{Contract: reference, Method: name}]
	return all || one
}

type Audience string

const (
	Host         Audience = "host"
	Professional Audience = "professional"
)

func (c *Coordinator) Contract(ctx context.Context, source plugin.ContributionSource) (*plugincontract.Capability, error) {
	release, err := c.Release(ctx, plugin.Dependency{InstallationID: source.Installation, Digest: source.Release})
	if errors.Is(err, plugin.ErrNotFound) {
		return nil, plugin.ErrStale
	}
	if err != nil {
		return nil, err
	}
	declared, err := source.Match(release)
	return declared.Contract, err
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
