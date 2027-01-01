package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// channel connects one view to one socket, from the opening packet to the close frame.
type channel struct {
	console *console
	view    *view
	socket  *websocket.Conn
	ctx     context.Context
	cancel  context.CancelFunc

	writeFailed atomic.Bool
	// orderly means the client ended the exchange and waits for the close frame.
	orderly bool
	// keep leaves the terminal running for a client that can still resume it.
	keep bool
}

func (c *console) serve(w http.ResponseWriter, r *http.Request) {
	v, originHost := c.claim(r)
	if v == nil {
		http.Error(w, "workspace channel unavailable", http.StatusForbidden)
		return
	}
	defer c.connections.Done()
	socket, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{originHost}})
	if err != nil {
		c.retire(v, false)
		return
	}
	socket.SetReadLimit(64 << 10)
	ctx, cancel := context.WithCancel(c.ctx)
	v.lifetime = ctx
	connected := &channel{console: c, view: v, socket: socket, ctx: ctx, cancel: cancel}
	defer connected.end()
	connected.run()
}

func (c *channel) run() {
	if err := c.open(); err != nil {
		// A client that left before it opened anything makes this write fail.
		_ = c.emit(problem(err))
		return
	}
	// Closing the surface ends its stream, so it precedes the join.
	var streaming sync.WaitGroup
	defer func() {
		c.cancel()
		c.release()
		streaming.Wait()
	}()
	ready := event{Type: eventReady}
	if c.view.resumable() {
		ready.Resume = c.view.id
	}
	if c.emit(ready) != nil {
		return
	}
	streaming.Go(func() {
		c.view.surface.stream(c.ctx, c.emit)
		c.cancel()
	})
	for c.ctx.Err() == nil && c.receive() {
	}
}

func (c *channel) open() error {
	opening, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	first, err := readPacket(opening, c.socket)
	cancel()
	if err != nil {
		return err
	}
	if first.Type != packetOpen || first.Width == 0 || first.Height == 0 || c.view.kind == contract.Terminal && !terminalSize(first) {
		return errInvalidPacket
	}
	folder, err := os.Stat(c.view.directory)
	if err != nil || !os.SameFile(c.view.folder, folder) {
		return reject(surfaceUnavailable, "the workspace directory changed before opening")
	}
	if err := c.console.admit(c.view, first); err != nil {
		return err
	}
	return c.attach(first)
}

// attach starts the surface, or resizes the terminal that the client came back for.
func (c *channel) attach(first packet) (err error) {
	v := c.view
	switch {
	case v.kind == contract.Browser:
		v.surface, err = openBrowser(c.ctx, c.console.data, c.console.chrome, first)
	case v.program != nil:
		v.surface, err = watch(v.program, first.Width, first.Height)
	case first.Resume == "":
		v.surface, err = openTerminal(v.directory, first)
	default:
		first.Type = packetResize
		if _, err = v.surface.input(c.ctx, first); err != nil {
			err = errors.Join(err, v.surface.close())
		}
	}
	return err
}

// receive answers one packet and reports whether the exchange goes on.
func (c *channel) receive() bool {
	message, err := readPacket(c.ctx, c.socket)
	if errors.Is(err, errInvalidPacket) || err == nil && message.Type == packetOpen {
		return c.emit(problem(errInvalidPacket)) == nil
	}
	if err != nil {
		status := websocket.CloseStatus(err)
		c.orderly = status == websocket.StatusNormalClosure || status == websocket.StatusNoStatusRcvd
		c.keep = c.view.resumable() && !c.orderly && c.ctx.Err() == nil
		return false
	}
	if message.Type == packetStop || message.Type == packetDetach && c.view.kind == contract.Terminal {
		c.orderly = true
		c.keep = message.Type == packetDetach && c.view.resumable()
		return false
	}
	if message.Type == packetShare {
		return c.emit(c.console.share(c.view, message)) == nil
	}
	result, err := c.view.surface.input(c.ctx, message)
	if err != nil {
		result = problem(err)
	}
	return result.Type == "" || c.emit(result) == nil
}

func (c *channel) emit(e event) error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	// Canceling an in-flight WebSocket write tears down the transport.
	// Let the last frame finish within its deadline when a view retires.
	writing, cancel := context.WithTimeout(c.console.ctx, 3*time.Second)
	defer cancel()
	err := wsjson.Write(writing, c.socket, e)
	if err != nil && c.ctx.Err() == nil {
		c.writeFailed.Store(true)
	}
	if err == nil && e.Type == eventExit {
		// End a completed PTY by handshake before canceling its blocked reader.
		c.finish()
	}
	return err
}

// release closes the surface unless its client was cut off and may come back.
func (c *channel) release() {
	if c.view.resumable() && c.console.ctx.Err() == nil && !c.orderly && c.writeFailed.Load() {
		c.keep = true
	}
	if c.keep {
		return
	}
	if err := c.view.surface.close(); err != nil {
		slog.WarnContext(c.console.ctx, "workspace console: release surface", "error", err)
	}
}

// end retires the view first: a closed socket is the client's signal to resume, so
// by then the detached PTY is published or the surface is gone.
func (c *channel) end() {
	c.cancel()
	c.console.retire(c.view, c.keep)
	if c.orderly {
		c.finish()
		return
	}
	_ = c.socket.CloseNow()
}

func (c *channel) finish() {
	if err := c.socket.Close(websocket.StatusNormalClosure, ""); err != nil && !errors.Is(err, net.ErrClosed) {
		slog.WarnContext(c.console.ctx, "workspace console: close channel", "error", err)
	}
}
