package client

import (
	"bytes"
	"context"
	"fmt"
	"iter"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

type methodMeta struct {
	Name                    string
	Kind                    methodKind
	Operation               operation
	Result                  reflect.Type
	Event                   reflect.Type
	ReturnsDecision         bool
	ResultNullable          bool
	AcknowledgementMismatch func(parameters, result any) string
}

func lookupMethod(name string) (methodMeta, bool) { meta, ok := methodMetadata[name]; return meta, ok }

func (m methodMeta) decodeResult(encoded []byte, parameters any) (any, error) {
	if m.ResultNullable && bytes.Equal(bytes.TrimSpace(encoded), []byte("null")) {
		return reflect.Zero(m.Result).Interface(), nil
	}
	target := reflect.New(m.Result)
	if err := protocol.DecodeResponse(encoded, target.Interface()); err != nil {
		return nil, invalidRemote("response violates the runtime contract")
	}
	value := target.Elem().Interface()
	switch request := parameters.(type) {
	case protocol.WatchRuntimeRequest:
		start := value.(*protocol.CatalogStart)
		if start.ReadyAt.IsZero() || !slices.EqualFunc(start.Topics, request.Topics, protocol.Topic.Equal) {
			return nil, invalidRemote("catalog acknowledgement differs from requested topics")
		}
	case protocol.GetSessionSnapshotRequest:
		if !value.(*protocol.SessionView).Matches(request.SessionID) {
			return nil, invalidRemote("snapshot contains another session history")
		}
	case protocol.WatchSessionRequest:
		if !value.(*protocol.SessionView).Matches(request.SessionID) {
			return nil, invalidRemote("session watch opened another session history")
		}
	case protocol.ListItemsRequest:
		if !value.(*protocol.ItemPage).BelongsTo(request.SessionKey) {
			return nil, invalidRemote("item page contains another session history")
		}
	case protocol.WatchShellRequest:
		start := value.(*protocol.ShellStart)
		from := request.Offset
		if from == "" {
			from = "0"
		}
		if start.Shell.SessionID != request.SessionID || start.Shell.ID != request.ShellID || start.From != from {
			return nil, invalidRemote("shell watch acknowledged another process or position")
		}
	}
	if check := m.AcknowledgementMismatch; check != nil {
		if field := check(parameters, value); field != "" {
			return nil, invalidRemote(fmt.Sprintf("%s acknowledgement field %q does not match its request", m.Name, field))
		}
	}
	return value, nil
}

type methodKind uint8

const (
	unaryMethod methodKind = iota + 1
	streamMethod
)

type operation uint8

const (
	queryOperation operation = iota + 1
	commandOperation
	subscriptionOperation
	extensionOperation
)

// An extension's signature is server-owned. The presence of a key selects
// the client's transport guarantees. Runtime validates the declared kind.
func invocationOperation(meta methodMeta, options protocol.CommandOptions) operation {
	if meta.Operation != extensionOperation {
		return meta.Operation
	}
	if options.IdempotencyKey != "" {
		return commandOperation
	}
	return queryOperation
}

func (c *Client) invoke[Request, Response any](
	ctx context.Context,
	name string,
	request Request,
	options protocol.CommandOptions,
) (Response, error) {
	var zero Response
	if c == nil {
		return zero, ErrClosed
	}
	result, err := c.invokeOperation(ctx, name, request, options)
	if err != nil {
		return zero, err
	}
	return result.Response[Response](name)
}

func (c *Client) invokeAck[Request any](
	ctx context.Context,
	name string,
	request Request,
	options protocol.CommandOptions,
) error {
	_, err := c.invoke[Request, struct{}](ctx, name, request, options)
	return err
}

func (c *Client) invokeStream[Request, Ack, Event any](
	ctx context.Context,
	name string,
	request Request,
	options protocol.CommandOptions,
) (Ack, iter.Seq2[Event, error], error) {
	var zero Ack
	if c == nil {
		return zero, nil, ErrClosed
	}
	result, err := c.invokeOperation(ctx, name, request, options)
	if err != nil {
		return zero, nil, err
	}
	return result.Stream[Ack, Event](name)
}
