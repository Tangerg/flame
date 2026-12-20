package client

import (
	"context"
	"errors"
	"io"
	"iter"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
	"github.com/Tangerg/sse"
)

func remoteEvents(call *remoteCall, body io.ReadCloser, reader *sse.Reader, requestID string, eventType reflect.Type, operation operation, parameters, acknowledgement any) iter.Seq2[any, error] {
	// A stream can be abandoned before iteration. Once the acknowledgement has
	// transferred the body, cancellation must release it without an iterator.
	release := sync.OnceFunc(func() { call.finish(body) })
	stopRelease := context.AfterFunc(call.ctx, release)
	var consumed atomic.Bool
	shell, _ := acknowledgement.(*protocol.ShellStart)
	var at string
	var received, more bool
	var nextChunk uint64
	if shell != nil {
		at = shell.From
	}
	var catalog protocol.WatchRuntimeRequest
	if requested, ok := parameters.(protocol.WatchRuntimeRequest); ok {
		for _, topic := range requested.Topics {
			catalog.Topics = append(catalog.Topics, topic.Clone())
		}
	}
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
			event, err := decodeRemoteEvent(frame, requestID, eventType)
			if err != nil {
				fail(err)
				return
			}
			terminal := false
			switch event := event.(type) {
			case protocol.CatalogEvent:
				if !catalog.Accepts(event) {
					fail(invalidRemote("catalog event outside subscription"))
					return
				}
			case protocol.SessionEvent:
				terminal = event.Reset != nil
				if change := event.Change; change != nil {
					if change.Info != nil && change.Info.ID != watch.SessionID {
						fail(invalidRemote("session change belongs to another session"))
						return
					}
					if change.Cursor == position {
						continue
					}
					if change.Previous != position {
						fail(invalidRemote("session change does not continue the acknowledged view"))
						return
					}
					position = change.Cursor
				}
			case protocol.PluginStreamEvent:
				terminal = event.Result != nil
				if terminal {
					start := acknowledgement.(*protocol.PluginStart)
					result := event.Result
					if operation == commandOperation && (result.Kind != "command" || result.Decision == nil || !reflect.DeepEqual(start.Receipt, &result.Decision.Receipt)) ||
						operation == queryOperation && (result.Kind != "query" || (result.Value == nil) == (result.Failure == nil)) {
						fail(invalidRemote("plugin result does not match its stream"))
						return
					}
				} else {
					if event.Chunk == nil || event.Chunk.Seq != strconv.FormatUint(nextChunk, 10) {
						fail(invalidRemote("out of order plugin chunk"))
						return
					}
					nextChunk++
				}
			case protocol.ShellEvent:
				switch {
				case event.Data != nil:
					page := event.Data
					base, err := strconv.ParseUint(at, 10, 64)
					next := base + uint64(len(page.Bytes))
					if err != nil || next < base || page.ShellID != shell.Shell.ID || page.Offset != at || page.Next != strconv.FormatUint(next, 10) || page.HasMore && len(page.Bytes) == 0 {
						fail(invalidRemote("shell data does not continue the acknowledged byte stream"))
						return
					}
					received, more, at = true, page.HasMore, page.Next
				case event.Exit != nil:
					if !received || more || event.Exit.ShellID != shell.Shell.ID || event.Exit.Next != at {
						fail(invalidRemote("shell exit does not follow the last log page"))
						return
					}
					terminal = true
				case event.Gap != nil:
					first, err := strconv.ParseUint(event.Gap.First, 10, 64)
					requested, reqErr := strconv.ParseUint(at, 10, 64)
					next, nextErr := strconv.ParseUint(event.Gap.Next, 10, 64)
					if err != nil || reqErr != nil || nextErr != nil || event.Gap.Requested != at || first <= requested || next < first {
						fail(invalidRemote("shell gap does not identify a missing byte interval"))
						return
					}
					terminal = true
				}

			}
			if !yield(event, nil) || terminal {
				return
			}
		}
		fail(call.readError(io.ErrUnexpectedEOF))
	}
}

const rpcSSEEvent = "rpc"

func decodeRemoteEvent(frame sse.ReceivedMessage, requestID string, eventType reflect.Type) (any, error) {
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
	if notification.Method == notificationStreamError {
		terminal, err := protocol.DecodeStreamError(notification.Params)
		if err != nil || frame.IDSet || requestID != "" && terminal.Failure.RequestID != "" && terminal.Failure.RequestID != requestID {
			return nil, invalidRemote("invalid stream failure")
		}
		return nil, terminal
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
	case reflect.TypeFor[protocol.ShellEvent]():
		if frame.IDSet {
			return nil, invalidRemote("unexpected event id on shell notification")
		}
		switch notification.Method {
		case notificationShellData:
			value, err := decodeRemote[protocol.ShellData](notification.Params)
			return protocol.ShellEvent{Data: &value}, err
		case notificationShellExit:
			value, err := decodeRemote[protocol.ShellExit](notification.Params)
			return protocol.ShellEvent{Exit: &value}, err
		case notificationShellGap:
			value, err := decodeRemote[protocol.ShellGap](notification.Params)
			return protocol.ShellEvent{Gap: &value}, err
		default:
			return nil, invalidRemote("unexpected shell notification")
		}
	case reflect.TypeFor[protocol.PluginStreamEvent]():

		if !frame.IDSet && frame.ID == "" {
			switch notification.Method {
			case notificationPluginChunk:
				chunk, err := decodeRemote[protocol.PluginChunk](notification.Params)
				return protocol.PluginStreamEvent{Chunk: &chunk}, err
			case notificationPluginResult:
				result, err := decodeRemote[protocol.PluginReply](notification.Params)
				return protocol.PluginStreamEvent{Result: &result}, err
			}
		}
		return nil, invalidRemote("unexpected plugin stream notification")
	case reflect.TypeFor[protocol.CatalogEvent]():
		if !frame.IDSet && frame.ID == "" {
			switch notification.Method {
			case notificationCatalogInvalidate:
				invalidate, err := decodeRemote[protocol.Invalidation](notification.Params)
				return protocol.CatalogEvent{Invalidate: &invalidate}, err
			case notificationCatalogResync:
				resync, err := decodeRemote[protocol.CatalogResync](notification.Params)
				return protocol.CatalogEvent{Resync: &resync}, err
			}
		}
		return nil, invalidRemote("unexpected catalog notification")
	default:
		return nil, invalidRemote("unknown operation event type")
	}
}
