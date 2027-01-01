package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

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
}

func (c *console) serve(w http.ResponseWriter, r *http.Request) {
	v, originHost := c.claim(r)
	if v == nil {
		http.Error(w, "workspace channel unavailable", http.StatusForbidden)
		return
	}
	defer c.release(v)
	socket, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{originHost}})
	if err != nil {
		return
	}
	defer socket.CloseNow()
	socket.SetReadLimit(64 << 10)
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	v.lifetime = ctx
	(&channel{console: c, view: v, socket: socket, ctx: ctx, cancel: cancel}).run()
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
		if err := c.view.surface.close(); err != nil {
			slog.WarnContext(c.console.ctx, "workspace console: release surface", "error", err)
		}
		streaming.Wait()
	}()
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
	shown := c.view.terminal
	if first.Type != packetOpen || first.Width == 0 || first.Height == 0 || shown != nil && !terminalSize(first) {
		return errInvalidPacket
	}
	if shown != nil {
		c.view.surface, err = shown.show(first.Width, first.Height)
		return err
	}
	folder, err := os.Stat(c.view.directory)
	if err != nil || !os.SameFile(c.view.folder, folder) {
		return reject(surfaceUnavailable, "the workspace directory changed before opening")
	}
	// A nil *browser in the interface would count as a surface.
	opened, err := openBrowser(c.ctx, c.console.data, c.console.chrome, first)
	if err != nil {
		return err
	}
	c.view.surface = opened
	return nil
}

// receive answers one packet and reports whether the exchange goes on.
func (c *channel) receive() bool {
	message, err := readPacket(c.ctx, c.socket)
	if errors.Is(err, errInvalidPacket) || err == nil && message.Type == packetOpen {
		return c.emit(problem(errInvalidPacket)) == nil
	}
	if err != nil {
		return false
	}
	if message.Type == packetShare && c.view.terminal == nil {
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
	if err == nil && e.Type == eventExit {
		// End a completed PTY by handshake before canceling its blocked reader.
		if err := c.socket.Close(websocket.StatusNormalClosure, ""); err != nil && !errors.Is(err, net.ErrClosed) {
			slog.WarnContext(c.console.ctx, "workspace console: close channel", "error", err)
		}
	}
	return err
}
