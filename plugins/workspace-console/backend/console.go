package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	channelPath = "/workspace/"
	maxViews    = 8
	maxTickets  = 32
	ticketTTL   = 30 * time.Second
)

type target struct {
	session, kind, project, directory string
	folder                            os.FileInfo
}

type ticket struct {
	target
	origin  string
	expires time.Time
}

type surface interface {
	stream(context.Context, func(event) error)
	input(context.Context, packet) (event, error)
	observe(context.Context) (observation, error)
	close() error
}

type view struct {
	target
	surface
	lifetime       context.Context
	share          string
	sharedDocument uint64
	id             string
	origin         string
	detached       chan struct{}
}

type console struct {
	ctx    context.Context
	cancel context.CancelFunc
	data   string
	chrome string

	mu          sync.Mutex
	server      *http.Server
	address     string
	serverDone  chan error
	closed      bool
	opening     int
	tickets     map[string]ticket
	views       map[string]*view
	shares      map[string]*view
	connections sync.WaitGroup
}

type observation struct {
	URL   string `json:"url,omitempty"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
}

func refused(message string) error {
	return &frame.Refusal{Code: "workspace_console_unavailable", Message: message}
}

func newConsole(ctx context.Context, data, chrome string) *console {
	ctx, cancel := context.WithCancel(ctx)
	return &console{
		ctx: ctx, cancel: cancel, data: data, chrome: chrome,
		tickets: make(map[string]ticket), views: make(map[string]*view), shares: make(map[string]*view),
	}
}

func localOrigin(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.String() != raw {
		return "", false
	}
	switch u.Scheme {
	case "http", "https":
		switch u.Hostname() {
		case "127.0.0.1", "::1", "localhost", "wails.localhost":
			return u.Host, true
		}
	case "wails":
		if u.Host == "localhost" || u.Host == "wails" || u.Host == "wails.localhost" {
			return u.Host, true
		}
	}
	return "", false
}

func (c *console) prepare(ctx context.Context, runtime *runtimeclient.Client, in contract.ChannelRequest) (contract.ChannelAddress, error) {
	var empty contract.ChannelAddress
	if _, valid := localOrigin(in.Origin); !valid {
		return empty, refused("open the console from the desktop app or the local Flame web app")
	}
	if runtime == nil {
		return empty, refused("connect the workspace console to runtime first")
	}
	if in.Surface != "terminal" && in.Surface != "browser" {
		return empty, refused("the requested workspace surface is unavailable")
	}
	session, err := runtime.GetSession(ctx, protocol.GetSessionRequest{SessionID: in.SessionID})
	if err != nil {
		return empty, err
	}
	if session.ProjectID != in.Project || session.WorkspaceID == "" {
		return empty, refused("the session no longer belongs to the selected project and workspace")
	}
	workspace, err := runtime.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRoot, RootID: session.WorkspaceID}})
	if err != nil {
		return empty, err
	}
	directory := workspace.Root.HostPath
	if workspace.State != protocol.WorkspaceReady || !filepath.IsAbs(directory) || directory != in.Directory {
		return empty, refused("the selected directory is not the session workspace")
	}
	folder, err := os.Stat(directory)
	if err != nil || !folder.IsDir() {
		return empty, refused("the current workspace directory is unavailable on the runtime host")
	}
	scope := target{session: session.ID, kind: in.Surface, project: session.ProjectID, directory: directory, folder: folder}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.ctx.Err() != nil {
		return empty, refused("the workspace console is shutting down")
	}
	now := time.Now()
	for key, pending := range c.tickets {
		if !pending.expires.After(now) {
			delete(c.tickets, key)
		}
	}
	if len(c.tickets)+c.opening >= maxTickets {
		return empty, refused("close an open workspace surface before opening another")
	}
	if c.server == nil {
		if err := c.listen(); err != nil {
			return empty, err
		}
	}
	id := rand.Text()
	c.tickets[id] = ticket{target: scope, origin: in.Origin, expires: now.Add(ticketTTL)}
	return contract.ChannelAddress{URL: "ws://" + c.address + channelPath + id}, nil
}

func (c *console) listen() error {
	listener, err := new(net.ListenConfig).Listen(c.ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	c.address = listener.Addr().String()
	server := &http.Server{Handler: http.HandlerFunc(c.serve), ReadHeaderTimeout: 3 * time.Second, MaxHeaderBytes: 8 << 10}
	c.server, c.serverDone = server, make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		c.serverDone <- err
	}()
	return nil
}

func (c *console) close() error {
	c.cancel()
	c.mu.Lock()
	c.closed = true
	clear(c.tickets)
	server := c.server
	c.mu.Unlock()
	if server == nil {
		return nil
	}
	err := server.Close()
	c.connections.Wait()
	return errors.Join(err, <-c.serverDone)
}

func (c *console) claim(request *http.Request) (*view, string) {
	origin := request.Header.Get("Origin")
	host, valid := localOrigin(origin)
	if !valid || request.Method != http.MethodGet || len(request.Header.Values("Origin")) != 1 || request.RequestURI != request.URL.Path || !strings.HasPrefix(request.URL.Path, channelPath) {
		return nil, ""
	}
	id := strings.TrimPrefix(request.URL.Path, channelPath)
	c.mu.Lock()
	defer c.mu.Unlock()
	t, found := c.tickets[id]
	if !found || c.closed || c.ctx.Err() != nil || request.Host != c.address || t.origin != origin || !t.expires.After(time.Now()) {
		return nil, ""
	}
	delete(c.tickets, id)
	c.opening++
	c.connections.Add(1)
	return &view{target: t.target, origin: origin}, host
}

// A reconnect token stays on the local socket. It is never a Runtime command
// argument, a share reference or an address in the browser history.
func (c *console) admit(v *view, first packet) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return reject(surfaceUnavailable, "workspace console is shutting down")
	}
	if first.Resume != "" {
		previous := c.views[first.Resume]
		if previous == nil || previous.detached == nil || v.kind != "terminal" || previous.session != v.session ||
			previous.project != v.project || previous.origin != v.origin || !os.SameFile(previous.folder, v.folder) {
			return reject(resumeDenied, "the terminal cannot be reconnected in this workspace")
		}
		close(previous.detached)
		v.surface = previous.surface
		v.id = previous.id
	} else {
		if len(c.views) >= maxViews {
			return reject(surfaceUnavailable, "close a workspace surface before opening another")
		}
		v.id = rand.Text()
	}
	c.opening--
	c.views[v.id] = v
	return nil
}

func (c *console) retire(v *view, keep bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v.id == "" {
		c.opening--
		return
	}
	delete(c.shares, v.share)
	if !keep {
		delete(c.views, v.id)
		return
	}
	v.detached = make(chan struct{})
	c.connections.Go(func() {
		timer := time.NewTimer(time.Minute)
		defer timer.Stop()
		select {
		case <-v.detached:
			return
		case <-timer.C:
		case <-c.ctx.Done():
		}
		c.mu.Lock()
		if c.views[v.id] != v {
			c.mu.Unlock()
			return
		}
		delete(c.views, v.id)
		c.mu.Unlock()
		if err := v.surface.close(); err != nil {
			fmt.Fprintln(os.Stderr, "workspace console: release detached terminal:", err)
		}
	})
}

func (c *console) serve(w http.ResponseWriter, r *http.Request) {
	v, originHost := c.claim(r)
	if v == nil {
		http.Error(w, "workspace channel unavailable", http.StatusForbidden)
		return
	}
	defer c.connections.Done()
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{originHost}})
	if err != nil {
		c.retire(v, false)
		return
	}
	finish := func() {
		if err := conn.Close(websocket.StatusNormalClosure, ""); err != nil && !errors.Is(err, net.ErrClosed) {
			fmt.Fprintln(os.Stderr, "workspace console: close channel:", err)
		}
	}
	var keep, orderly bool
	defer func() {
		// A closed socket is the client's signal to resume. Publish the
		// detached PTY or release the surface before sending the close frame.
		c.retire(v, keep)
		if orderly {
			finish()
		} else {
			_ = conn.CloseNow()
		}
	}()
	conn.SetReadLimit(64 << 10)
	ctx, cancel := context.WithCancel(c.ctx)
	v.lifetime = ctx
	defer cancel()
	var writeFailed atomic.Bool
	emit := func(e event) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Canceling an in-flight WebSocket write tears down the transport.
		// Let the last frame finish within its deadline when a view retires.
		writing, cancel := context.WithTimeout(c.ctx, 3*time.Second)
		defer cancel()
		err := wsjson.Write(writing, conn, e)
		if err != nil && ctx.Err() == nil {
			writeFailed.Store(true)
		}
		if err == nil && e.Type == "exit" {
			// End a completed PTY by handshake before canceling its blocked reader.
			finish()
		}
		return err
	}

	opening, finishOpening := context.WithTimeout(ctx, 10*time.Second)
	first, err := readPacket(opening, conn)
	finishOpening()
	if err != nil {
		if errors.Is(err, errInvalidPacket) {
			_ = emit(problem(err))
		}
		return
	}
	if first.Type != "open" || first.Width == 0 || first.Height == 0 || v.kind == "terminal" && !terminalSize(first) {
		_ = emit(problem(errInvalidPacket))
		return
	}
	folder, err := os.Stat(v.directory)
	if err != nil || !os.SameFile(v.folder, folder) {
		_ = emit(problem(reject(surfaceUnavailable, "the workspace directory changed before opening")))
		return
	}
	if err := c.admit(v, first); err != nil {
		_ = emit(problem(err))
		return
	}
	switch v.kind {
	case "terminal":
		if first.Resume == "" {
			v.surface, err = openTerminal(v.directory, first)
		} else {
			first.Type = "resize"
			_, err = v.surface.input(ctx, first)
			if err != nil {
				err = errors.Join(err, v.surface.close())
			}
		}
	case "browser":
		v.surface, err = openBrowser(ctx, c.data, c.chrome, first)
	}
	if err != nil {
		_ = emit(problem(err))
		return
	}
	// Closing the surface ends its stream, so it precedes the join.
	var streaming sync.WaitGroup
	defer func() {
		cancel()
		if v.kind == "terminal" && c.ctx.Err() == nil && !orderly && writeFailed.Load() {
			keep = true
		}
		if !keep {
			if err := v.surface.close(); err != nil {
				fmt.Fprintln(os.Stderr, "workspace console: release surface:", err)
			}
		}
		streaming.Wait()
	}()
	ready := event{Type: "ready"}
	if v.kind == "terminal" {
		ready.Resume = v.id
	}
	if err := emit(ready); err != nil {
		return
	}
	streaming.Go(func() {
		v.surface.stream(ctx, emit)
		cancel()
	})
	for ctx.Err() == nil {
		message, err := readPacket(ctx, conn)
		if errors.Is(err, errInvalidPacket) || err == nil && message.Type == "open" {
			if emit(problem(errInvalidPacket)) != nil {
				return
			}
			continue
		}
		if err != nil {
			status := websocket.CloseStatus(err)
			orderly = status == websocket.StatusNormalClosure || status == websocket.StatusNoStatusRcvd
			keep = v.kind == "terminal" && !orderly && ctx.Err() == nil
			return
		}
		if message.Type == "stop" || message.Type == "detach" && v.kind == "terminal" {
			orderly = true
			keep = message.Type == "detach"
			return
		}
		if message.Type == "share" {
			if err := emit(c.share(v, message)); err != nil {
				return
			}
			continue
		}
		result, err := v.surface.input(ctx, message)
		if err != nil {
			result = problem(err)
		}
		if result.Type != "" && emit(result) != nil {
			return
		}
	}
}

func (v *view) currentDocument() uint64 {
	if b, ok := v.surface.(*browser); ok {
		return b.chrome.document.Load()
	}
	return 0
}

func (c *console) share(v *view, request packet) event {
	c.mu.Lock()
	defer c.mu.Unlock()
	document := v.currentDocument()
	if request.Enabled && v.kind == "browser" && (document == 0 || request.Document != document) {
		return problem(reject(staleDocument, "select the current page to share it"))
	}
	if !request.Enabled || document != v.sharedDocument {
		delete(c.shares, v.share)
		v.share = ""
	}
	if request.Enabled && v.share == "" {
		v.sharedDocument = document
		v.share = rand.Text()
		c.shares[v.share] = v
	}
	return event{Type: "shared", Reference: v.share, Document: document}
}

func (c *console) inspect(ctx context.Context, kind, reference string) (observation, error) {
	unavailable := refused("the live share is unavailable for this workspace")
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || invocation.Origin != extension.Model {
		return observation{}, unavailable
	}
	captured, err := pluginsdk.ToolContextFromContext(ctx)
	if err != nil {
		return observation{}, unavailable
	}
	folder, err := os.Stat(captured.CWD)
	if err != nil {
		return observation{}, unavailable
	}
	c.mu.Lock()
	v := c.shares[reference]
	if v != nil && v.sharedDocument != v.currentDocument() {
		v = nil
	}
	c.mu.Unlock()
	if v == nil || v.lifetime.Err() != nil || v.kind != kind || v.session != captured.SessionID || v.project != captured.Project || !os.SameFile(v.folder, folder) {
		return observation{}, unavailable
	}
	result, err := v.surface.observe(ctx)
	c.mu.Lock()
	current := c.shares[reference] == v && v.lifetime.Err() == nil && v.sharedDocument == v.currentDocument()
	c.mu.Unlock()
	if !current {
		return observation{}, unavailable
	}
	return result, err
}
