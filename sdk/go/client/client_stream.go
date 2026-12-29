package client

import (
	"context"
	"fmt"
	"io"
	"iter"
	"reflect"
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
	"github.com/Tangerg/sse"
)

func remoteEvents(call *remoteCall, body io.ReadCloser, reader *sse.Reader, requestID string, eventType reflect.Type) iter.Seq2[any, error] {
	// Cancellation also owns the body when iteration never starts.
	release := func() { call.finish(body) }
	stopRelease := context.AfterFunc(call.ctx, release)
	return func(yield func(any, error) bool) {
		defer func() {
			if stopRelease() {
				release()
			} else {
				<-call.done
			}
		}()
		for frame, readErr := range reader.Messages() {
			// The SSE reader can hold frames after the transport closes.
			if err := call.readError(readErr); err != nil {
				yield(nil, err)
				return
			}
			event, err := decodeRemoteEvent(frame, requestID, eventType)
			if !yield(event, err) || err != nil {
				return
			}
		}
		yield(nil, call.readError(io.ErrUnexpectedEOF))
	}
}

// The acknowledgement and each delivered event belong to the caller.
func matchesCatalog(topics []protocol.Topic, event protocol.CatalogEvent) bool {
	if event.Invalidate != nil {
		return event.Resync == nil && !event.Invalidate.At.IsZero() && slices.ContainsFunc(topics, event.Invalidate.Topic.Equal)
	}
	if event.Resync == nil {
		return false
	}
	for _, topic := range event.Resync.Topics {
		if !slices.ContainsFunc(topics, topic.Equal) {
			return false
		}
	}
	return true
}

// Retain only the identity and position needed for the next event.
func checkedEvents(acknowledgement any, events iter.Seq2[any, error]) iter.Seq2[any, error] {
	var catalog []protocol.Topic
	var session protocol.SessionKey
	var shell shellStream
	var receipt *protocol.Receipt
	switch start := acknowledgement.(type) {
	case *protocol.CatalogStart:
		catalog = protocol.CloneTopics(start.Topics)
	case *protocol.SessionView:
		session = start.Info.Key()
	case *protocol.ShellStart:
		shell = shellStream{id: start.Shell.ID, at: start.From}
	case *protocol.PluginStart:
		if start.Receipt != nil {
			receipt = new(start.Receipt.Clone())
		}
	}

	var consumed atomic.Bool
	return func(yield func(any, error) bool) {
		if !consumed.CompareAndSwap(false, true) {
			yield(nil, ErrClosed)
			return
		}
		var nextChunk uint64
		for event, err := range events {
			terminal := false
			if err == nil {
				switch event := event.(type) {
				case protocol.CatalogEvent:
					if !matchesCatalog(catalog, event) {
						err = invalidRemote("catalog event outside subscription")
					}
				case protocol.SessionEvent:
					terminal = event.Reset != nil
					if event.Change != nil && event.Change.Info.Key() != session {
						err = invalidRemote("session change belongs to another session")
					}
				case protocol.PluginStreamEvent:
					terminal = event.Result != nil
					if terminal {
						err = checkPluginResult(receipt, *event.Result)
					} else if event.Chunk == nil || event.Chunk.Seq != strconv.FormatUint(nextChunk, 10) {
						err = invalidRemote("out of order plugin chunk")
					} else {
						nextChunk++
					}
				case protocol.ShellEvent:
					terminal = event.Exit != nil
					err = shell.accept(event)
				}
			}
			if err != nil {
				if receipt != nil {
					err = fmt.Errorf("%w: %w", ErrAcknowledgementUnknown, err)
				}
				yield(nil, err)
				return
			}
			if !yield(event, nil) || terminal {
				return
			}
		}
	}
}

func checkPluginResult(receipt *protocol.Receipt, result protocol.PluginReply) error {
	if receipt != nil {
		if result.Kind != protocol.PluginCommand || result.Decision == nil || !receipt.Equal(result.Decision.Receipt) {
			return invalidRemote("plugin result does not match its command")
		}
	} else if result.Kind != protocol.PluginQuery || (result.Value == nil) == (result.Failure == nil) {
		return invalidRemote("plugin result does not match its query")
	}
	return nil
}

type shellStream struct {
	id, at string
	atTail bool
}

func (s *shellStream) accept(event protocol.ShellEvent) error {
	if exit := event.Exit; exit != nil {
		if event.Data != nil || !s.atTail || exit.ShellID != s.id || exit.Next != s.at {
			return invalidRemote("shell exit does not follow the last log page")
		}
		return nil
	}
	page := event.Data
	if page == nil || page.ShellID != s.id || page.Offset != s.at || page.HasMore && len(page.Bytes) == 0 {
		return invalidRemote("shell data does not continue the acknowledged byte stream")
	}
	base, err := strconv.ParseUint(s.at, 10, 64)
	next := base + uint64(len(page.Bytes))
	if err != nil || next < base || page.Next != strconv.FormatUint(next, 10) {
		return invalidRemote("shell data has the wrong byte count")
	}
	s.at, s.atTail = page.Next, !page.HasMore
	return nil
}

const rpcSSEEvent = "rpc"

func decodeRemoteEvent(frame sse.ReceivedMessage, requestID string, eventType reflect.Type) (any, error) {
	if frame.Event != rpcSSEEvent || frame.IDSet {
		return nil, invalidRemote("unexpected sse metadata")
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
		if err != nil || requestID != "" && terminal.Failure.RequestID != "" && terminal.Failure.RequestID != requestID {
			return nil, invalidRemote("invalid stream failure")
		}
		return nil, terminal
	}
	switch eventType {
	case reflect.TypeFor[protocol.SessionEvent]():
		switch notification.Method {
		case notificationSessionPreview:
			delta, err := decodeRemote[protocol.PreviewDelta](notification.Params)
			if err != nil {
				return nil, invalidRemote("invalid session preview")
			}
			return protocol.SessionEvent{Preview: &delta}, nil
		case notificationSessionPreviewEnd:
			end, err := decodeRemote[protocol.PreviewEnd](notification.Params)
			if err != nil {
				return nil, invalidRemote("invalid session preview boundary")
			}
			return protocol.SessionEvent{PreviewEnd: &end}, nil
		case notificationSessionChange:
			change, err := decodeRemote[protocol.ViewChange](notification.Params)
			if err != nil {
				return nil, invalidRemote("invalid session change")
			}
			return protocol.SessionEvent{Change: &change}, nil
		case notificationSessionReset:
			reset, err := decodeRemote[protocol.SessionReset](notification.Params)
			if err != nil || reset.Reason == "" {
				return nil, invalidRemote("invalid session reset")
			}
			return protocol.SessionEvent{Reset: &reset}, nil
		default:
			return nil, invalidRemote("unexpected session notification")
		}
	case reflect.TypeFor[protocol.ShellEvent]():
		switch notification.Method {
		case notificationShellData:
			value, err := decodeRemote[protocol.ShellData](notification.Params)
			return protocol.ShellEvent{Data: &value}, err
		case notificationShellExit:
			value, err := decodeRemote[protocol.ShellExit](notification.Params)
			return protocol.ShellEvent{Exit: &value}, err
		default:
			return nil, invalidRemote("unexpected shell notification")
		}
	case reflect.TypeFor[protocol.PluginStreamEvent]():
		switch notification.Method {
		case notificationPluginChunk:
			chunk, err := decodeRemote[protocol.PluginChunk](notification.Params)
			return protocol.PluginStreamEvent{Chunk: &chunk}, err
		case notificationPluginResult:
			result, err := decodeRemote[protocol.PluginReply](notification.Params)
			return protocol.PluginStreamEvent{Result: &result}, err
		default:
			return nil, invalidRemote("unexpected plugin stream notification")
		}
	case reflect.TypeFor[protocol.CatalogEvent]():
		switch notification.Method {
		case notificationCatalogInvalidate:
			invalidate, err := decodeRemote[protocol.Invalidation](notification.Params)
			return protocol.CatalogEvent{Invalidate: &invalidate}, err
		case notificationCatalogResync:
			resync, err := decodeRemote[protocol.CatalogResync](notification.Params)
			return protocol.CatalogEvent{Resync: &resync}, err
		default:
			return nil, invalidRemote("unexpected catalog notification")
		}
	default:
		return nil, invalidRemote("unknown operation event type")
	}
}
