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
	rootID, segmentID := runStreamIdentity(acknowledgement)
	shell, _ := parameters.(protocol.ReadSessionShellRequest)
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
			case protocol.RunEvent:
				matchesRun := event.RunID == rootID
				matchesSegment := event.SegmentID == segmentID
				if matchesRun != matchesSegment {
					fail(invalidRemote("event does not match the acknowledged root run and segment"))
					return
				}
				terminal = matchesRun && event.Event.Type.Terminal()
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
		// HTTP has no stream-error frame. EOF without the root boundary is a
		// detached observation, never evidence that durable execution finished.
		fail(call.readError(io.ErrUnexpectedEOF))
	}
}

const defaultSSEEvent = "message"

func decodeRemoteEvent(frame sse.ReceivedMessage, eventType reflect.Type) (any, error) {
	if frame.Event != defaultSSEEvent {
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
	case reflect.TypeFor[protocol.RunEvent]():
		return decodeRemoteRunEvent(frame, notification)
	case reflect.TypeFor[protocol.RuntimeEvent]():
		return decodeRemoteRuntimeEvent(frame, notification)
	default:
		return nil, invalidRemote("unknown operation event type")
	}
}

func decodeRemoteRunEvent(frame sse.ReceivedMessage, notification *jsonrpc.Request) (any, error) {
	if notification.Method != notificationRunEvent {
		return nil, invalidRemote("unexpected run notification")
	}
	event, err := decodeRemote[protocol.RunEvent](notification.Params)
	if err != nil {
		return nil, err
	}
	// A control block can set the same effective cursor without identifying this event.
	if event.Event.Type.Replayable() && (!frame.IDSet || frame.ID != event.EventID) {
		return nil, invalidRemote("event cursor does not match its sse id")
	}
	return event, nil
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

func runStreamIdentity(acknowledgement any) (string, string) {
	switch ack := acknowledgement.(type) {
	case *protocol.StartRunResponse:
		return ack.RunID, ack.SegmentID
	case *protocol.ResumeRunResponse:
		return ack.RunID, ack.SegmentID
	case *protocol.SubscribeRunResponse:
		return ack.RunID, ack.SegmentID
	default:
		return "", ""
	}
}
