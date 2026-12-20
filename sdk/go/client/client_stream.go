package client

import (
	"context"
	"errors"
	"io"
	"iter"
	"reflect"
	"sync"
	"sync/atomic"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
	"github.com/Tangerg/sse"
)

func remoteEvents(call *remoteCall, body io.ReadCloser, reader *sse.Reader, eventType reflect.Type, operation operation, parameters, acknowledgement any) iter.Seq2[any, error] {
	// A stream can be abandoned before iteration. Once the acknowledgement has
	// transferred the body, cancellation must release it without an iterator.
	release := sync.OnceFunc(func() { call.finish(body) })
	stopRelease := context.AfterFunc(call.ctx, release)
	var consumed atomic.Bool
	shell, _ := parameters.(protocol.ReadSessionShellRequest)
	watch, _ := parameters.(protocol.WatchSessionRequest)
	position := watch.After
	if opened, ok := acknowledgement.(*protocol.WatchStart); ok && opened.View != nil {
		position = opened.View.Cursor
	}
	return func(yield func(any, error) bool) {
		fail := func(err error) {
			if eventType == reflect.TypeFor[protocol.PluginStreamEvent]() && operation == commandOperation {
				err = errors.Join(ErrAcknowledgementUnknown, err)
			}
			yield(nil, err)
		}
		if !consumed.CompareAndSwap(false, true) {
			yield(nil, ErrClosed)
			return
		}
		defer release()
		defer stopRelease()
		for frame, readErr := range reader.Messages() {
			// The SSE reader can hold frames after the transport closes.
			if err := call.readError(readErr); err != nil {
				fail(err)
				return
			}
			event, err := decodeRemoteEvent(frame, eventType)
			if err != nil {
				fail(err)
				return
			}
			terminal := false
			switch event := event.(type) {
			case protocol.SessionEvent:
				terminal = event.Reset != nil
				if change := event.Change; change != nil {
					if (change.Info != nil && change.Info.ID != watch.SessionID) || change.Previous != position || change.Cursor == position {
						fail(invalidRemote("session change does not continue the acknowledged view"))
						return
					}
					position = change.Cursor
				}
			case protocol.PluginStreamEvent:
				terminal = event.Kind == protocol.PluginStreamResult || event.Kind == protocol.PluginStreamFailure
			case protocol.SessionShellOutput:
				if event.ShellID != shell.ShellID || event.Offset != shell.Offset || event.NextOffset < event.Offset || event.HasMore && event.NextOffset == event.Offset {
					fail(invalidRemote("shell output does not match the requested log and offset"))
					return
				}
				shell.Offset = event.NextOffset
				terminal = event.Terminal()
			}
			if !yield(event, nil) || terminal {
				return
			}
		}
		fail(call.readError(io.ErrUnexpectedEOF))
	}
}

const rpcSSEEvent = "rpc"

func decodeRemoteEvent(frame sse.ReceivedMessage, eventType reflect.Type) (any, error) {
	if frame.Event != rpcSSEEvent {
		return nil, invalidRemote("unexpected sse event type")
	}
	message, err := protocol.DecodeRPCMessage(frame.Data)
	if err != nil {
		return nil, invalidRemote("invalid event envelope")
	}
	notification, ok := message.(*jsonrpc.Request)
	if !ok || notification.IsCall() {
		return nil, invalidRemote("stream frame is not a notification")
	}
	switch eventType {
	case reflect.TypeFor[protocol.SessionEvent]():
		switch notification.Method {
		case notificationSessionPreview:
			delta, err := decodeRemote[protocol.PreviewDelta](notification.Params)
			if err != nil || frame.IDSet {
				return nil, invalidRemote("invalid session preview")
			}
			return protocol.SessionEvent{Preview: &delta}, nil
		case notificationSessionPreviewEnd:
			end, err := decodeRemote[protocol.PreviewEnd](notification.Params)
			if err != nil || frame.IDSet {
				return nil, invalidRemote("invalid session preview boundary")
			}
			return protocol.SessionEvent{PreviewEnd: &end}, nil
		case notificationSessionChange:
			change, err := decodeRemote[protocol.ViewChange](notification.Params)
			if err != nil || !frame.IDSet || frame.ID != change.Cursor {
				return nil, invalidRemote("session change has no matching event id")
			}
			return protocol.SessionEvent{Change: &change}, nil
		case notificationSessionReset:
			reset, err := decodeRemote[protocol.SessionReset](notification.Params)
			if err != nil || frame.IDSet || reset.Reason == "" {
				return nil, invalidRemote("invalid session reset")
			}
			return protocol.SessionEvent{Reset: &reset}, nil
		default:
			return nil, invalidRemote("unexpected session notification")
		}
	case reflect.TypeFor[protocol.SessionShellOutput]():
		if notification.Method != notificationShellOutput || frame.ID != "" {
			return nil, invalidRemote("unexpected shell output notification")
		}
		return decodeRemoteValue(notification.Params, eventType)
	case reflect.TypeFor[protocol.PluginStreamEvent]():
		if notification.Method != notificationPluginStream || frame.ID != "" {
			return nil, invalidRemote("unexpected plugin stream notification")
		}
		return decodeRemoteValue(notification.Params, eventType)
	case reflect.TypeFor[protocol.RuntimeEvent]():
		return decodeRemoteRuntimeEvent(frame, notification)
	default:
		return nil, invalidRemote("unknown operation event type")
	}
}

func decodeRemoteRuntimeEvent(frame sse.ReceivedMessage, notification *jsonrpc.Request) (any, error) {
	if notification.Method != notificationRuntimeEvent || frame.ID != "" {
		return nil, invalidRemote("unexpected runtime notification")
	}
	decoded, err := decodeRemote[protocol.RuntimeEventNotification](notification.Params)
	if err != nil {
		return nil, err
	}
	return decoded.Event, nil
}
