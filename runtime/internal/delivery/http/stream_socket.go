package http

import (
	"bytes"
	"context"
	"encoding/binary"
	json "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/coder/websocket"
)

// Streams share the socket in turns of this size, so a large frame cannot hold
// up the others.
const streamTurnBytes = 64 << 10

type streamControlType string

const (
	// The page sends these three.
	streamOpen   streamControlType = "open"
	streamWindow streamControlType = "window"
	streamCancel streamControlType = "cancel"
	// The server answers with these two.
	streamResponse streamControlType = "response"
	streamEnd      streamControlType = "end"
)

// A text message opens with one line of control. The request body follows it.
// A binary message is response bytes after the stream's four-byte number.
type streamControl struct {
	Type    streamControlType `json:"type"`
	Stream  uint32            `json:"stream"`
	Headers map[string]string `json:"headers,omitzero"`
	Status  int               `json:"status,omitzero"`
	Window  int               `json:"window,omitzero"`
}

// A browser opens at most six HTTP/1.1 connections to one host and every open
// stream keeps one of them. The socket carries all the streams of a window.
// Each stays a complete /rpc request that presents its own credentials.
type streamSocket struct {
	ctx     context.Context
	conn    *websocket.Conn
	upgrade *http.Request
	rpc     http.Handler

	running sync.WaitGroup
	mu      sync.Mutex
	streams map[uint32]*socketStream
}

func (s *Server) serveStreamSocket(w http.ResponseWriter, r *http.Request) {
	// Counted before the takeover, while net/http still waits for this handler.
	s.sockets.Add(1)
	defer s.sockets.Done()
	// The route has already compared the origin with this server's own list.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		recordError(r.Context(), "http.accept-stream-socket", err)
		return
	}
	conn.SetReadLimit(delivery.MaxRPCBodyBytes + http.DefaultMaxHeaderBytes)
	socket := &streamSocket{
		ctx: s.socketCtx, conn: conn, upgrade: r, rpc: s.streamed,
		streams: make(map[uint32]*socketStream),
	}
	drain := sync.OnceFunc(socket.drain)
	stop := context.AfterFunc(r.Context(), drain)
	defer stop()
	defer drain()
	for {
		kind, message, err := conn.Read(socket.ctx)
		if err != nil {
			return
		}
		if err := socket.receive(kind, message); err != nil {
			_ = conn.Close(websocket.StatusPolicyViolation, err.Error())
			return
		}
	}
}

// Canceling a socket read would tear down the connection before the last
// writes. Close admission first, then let every stream send its end message.
func (s *streamSocket) drain() {
	s.mu.Lock()
	streams := s.streams
	s.streams = nil
	s.mu.Unlock()
	for _, stream := range streams {
		stream.cancel()
	}
	s.running.Wait()
	_ = s.conn.Close(websocket.StatusGoingAway, "")
}

func (s *streamSocket) receive(kind websocket.MessageType, message []byte) error {
	head, body, _ := bytes.Cut(message, []byte{'\n'})
	var control streamControl
	if kind != websocket.MessageText || json.Unmarshal(head, &control) != nil {
		return errors.New("expected a stream control message")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.streams == nil {
		return nil
	}
	stream := s.streams[control.Stream]
	switch control.Type {
	case streamOpen:
		if stream != nil {
			return errors.New("the stream is already open")
		}
		s.openLocked(control, body)
	case streamWindow:
		if stream != nil {
			stream.grant(control.Window)
		}
	case streamCancel:
		if stream != nil {
			stream.cancel()
		}
	default:
		return errors.New("unknown stream control")
	}
	return nil
}

func (s *streamSocket) openLocked(control streamControl, body []byte) {
	ctx, cancel := context.WithCancel(s.upgrade.Context())
	stream := &socketStream{
		socket: s, id: control.Stream, ctx: ctx, cancel: cancel,
		header: make(http.Header), window: control.Window, granted: make(chan struct{}, 1),
	}
	s.streams[control.Stream] = stream

	request := s.upgrade.Clone(ctx)
	request.Method = http.MethodPost
	request.URL = &url.URL{Path: rpcPath}
	request.Header = make(http.Header, len(control.Headers)+1)
	for name, value := range control.Headers {
		request.Header.Set(name, value)
	}
	// The page cannot name another origin than the one its browser sent.
	request.Header["Origin"] = s.upgrade.Header["Origin"]
	request.Body = io.NopCloser(bytes.NewReader(body))
	request.ContentLength = int64(len(body))
	s.running.Go(func() {
		defer func() {
			s.mu.Lock()
			delete(s.streams, control.Stream)
			s.mu.Unlock()
			cancel()
			s.send(streamControl{Type: streamEnd, Stream: control.Stream})
		}()
		s.rpc.ServeHTTP(stream, request)
		stream.WriteHeader(http.StatusOK)
	})
}

// A write that fails closes the socket, which ends every stream on it. Control
// messages leave the report to that end.
func (s *streamSocket) send(control streamControl) {
	message, err := json.Marshal(control)
	if err != nil {
		panic(err)
	}
	_ = s.write(websocket.MessageText, message)
}

// Canceling a write closes the socket under every stream, so one that is
// canceled still lets its last message finish.
func (s *streamSocket) write(kind websocket.MessageType, message []byte) error {
	ctx, cancel := context.WithTimeout(s.ctx, streamWriteTimeout)
	defer cancel()
	return s.conn.Write(ctx, kind, message)
}

type socketStream struct {
	socket *streamSocket
	id     uint32
	ctx    context.Context
	cancel context.CancelFunc

	header   http.Header
	status   int
	deadline time.Time

	mu      sync.Mutex
	window  int
	granted chan struct{}
}

func (s *socketStream) Header() http.Header { return s.header }

func (s *socketStream) WriteHeader(status int) {
	if s.status != 0 {
		return
	}
	s.status = status
	headers := make(map[string]string, len(s.header))
	for name, values := range s.header {
		headers[name] = strings.Join(values, ", ")
	}
	s.socket.send(streamControl{Type: streamResponse, Stream: s.id, Status: status, Headers: headers})
}

func (s *socketStream) Write(data []byte) (int, error) {
	s.WriteHeader(http.StatusOK)
	written := 0
	for written < len(data) {
		size, err := s.reserve(min(len(data)-written, streamTurnBytes))
		if err != nil {
			return written, err
		}
		message := binary.BigEndian.AppendUint32(make([]byte, 0, 4+size), s.id)
		message = append(message, data[written:written+size]...)
		if err := s.socket.write(websocket.MessageBinary, message); err != nil {
			return written, err
		}
		written += size
	}
	return written, nil
}

// FlushError has nothing to do: every write is a message of its own.
func (s *socketStream) FlushError() error { return nil }

func (s *socketStream) SetWriteDeadline(deadline time.Time) error {
	s.deadline = deadline
	return nil
}

func (s *socketStream) grant(count int) {
	s.mu.Lock()
	s.window += count
	s.mu.Unlock()
	select {
	case s.granted <- struct{}{}:
	default:
	}
}

// The reader's window stands in for the connection's own flow control. A
// reader that falls behind holds up only its own stream.
func (s *socketStream) reserve(limit int) (int, error) {
	waiting := s.ctx
	if !s.deadline.IsZero() {
		var stop context.CancelFunc
		waiting, stop = context.WithDeadline(s.ctx, s.deadline)
		defer stop()
	}
	for {
		s.mu.Lock()
		size := min(limit, s.window)
		if size > 0 {
			s.window -= size
		}
		s.mu.Unlock()
		if size > 0 {
			return size, nil
		}
		select {
		case <-s.granted:
		case <-waiting.Done():
			return 0, waiting.Err()
		}
	}
}
