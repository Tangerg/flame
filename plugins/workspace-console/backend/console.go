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
	"time"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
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

func (t target) key() string { return t.session + "/" + t.kind }

type ticket struct {
	target
	origin  string
	expires time.Time
}

type surface interface {
	input(context.Context, packet) (event, error)
	observe(context.Context) (observation, error)
	close() error
}

type view struct {
	target
	surface
	lifetime context.Context
	share    string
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
	return &framecall.Refusal{Code: "workspace_console_unavailable", Message: message}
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

func (c *console) prepare(in contract.ChannelRequest) (contract.ChannelAddress, error) {
	var empty contract.ChannelAddress
	if _, valid := localOrigin(in.Origin); !valid {
		return empty, refused("open the console from the desktop app or the local Flame web app")
	}
	if err := identity.ValidateSession(in.SessionID); err != nil {
		return empty, refused("select a Flame session before opening the console")
	}
	if _, err := identity.ParseOptionalProject(in.Project); err != nil {
		return empty, refused("the project is invalid")
	}
	if in.Surface != "terminal" && in.Surface != "browser" {
		return empty, refused("the requested workspace surface is unavailable")
	}
	if !filepath.IsAbs(in.Directory) {
		return empty, refused("the current workspace has no local directory")
	}
	directory, err := filepath.EvalSymlinks(in.Directory)
	if err != nil {
		return empty, refused("the current workspace directory is unavailable on the Runtime host")
	}
	folder, err := os.Stat(directory)
	if err != nil || !folder.IsDir() {
		return empty, refused("the current workspace directory is unavailable on the Runtime host")
	}
	scope := target{session: in.SessionID, kind: in.Surface, project: in.Project, directory: directory, folder: folder}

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
	if c.views[scope.key()] != nil {
		return empty, refused("this surface is already open for the session")
	}
	if len(c.tickets) >= maxTickets || len(c.views) >= maxViews {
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
	if !valid || request.URL.RawQuery != "" || !strings.HasPrefix(request.URL.Path, channelPath) {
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
	if c.views[t.key()] != nil || len(c.views) >= maxViews {
		return nil, ""
	}
	v := &view{target: t.target}
	c.views[t.key()] = v
	c.connections.Add(1)
	return v, host
}

func (c *console) retire(v *view) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.shares, v.share)
	delete(c.views, v.key())
}

func (c *console) serve(w http.ResponseWriter, r *http.Request) {
	v, originHost := c.claim(r)
	if v == nil {
		http.Error(w, "workspace channel unavailable", http.StatusForbidden)
		return
	}
	defer c.connections.Done()
	defer c.retire(v)
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{originHost}})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(64 << 10)
	ctx, cancel := context.WithCancel(c.ctx)
	v.lifetime = ctx
	defer cancel()
	interrupt := context.AfterFunc(ctx, func() { _ = conn.CloseNow() })
	defer interrupt()
	emit := func(e event) error {
		writing, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		return wsjson.Write(writing, conn, e)
	}

	opening, finishOpening := context.WithTimeout(ctx, 10*time.Second)
	var first packet
	err = wsjson.Read(opening, conn, &first)
	finishOpening()
	if err != nil {
		return
	}
	if first.Type != "open" {
		_ = emit(problem(errors.New("missing workspace surface opening")))
		return
	}
	folder, err := os.Stat(v.directory)
	if err != nil || !os.SameFile(v.folder, folder) {
		_ = emit(problem(errors.New("the workspace directory changed before opening")))
		return
	}
	switch v.kind {
	case "terminal":
		v.surface, err = openTerminal(v.directory, first)
	case "browser":
		v.surface, err = openBrowser(ctx, c.data, c.chrome, first)
	}
	if err != nil {
		_ = emit(problem(err))
		return
	}
	defer func() {
		if err := v.surface.close(); err != nil {
			fmt.Fprintln(os.Stderr, "workspace console: release surface:", err)
		}
	}()
	if err := emit(event{Type: "ready"}); err != nil {
		return
	}
	if terminal, ok := v.surface.(*terminal); ok {
		reading := make(chan struct{})
		go func() {
			defer close(reading)
			terminal.stream(emit)
			cancel()
		}()
		defer func() {
			cancel()
			_ = terminal.close()
			<-reading
		}()
	}
	for ctx.Err() == nil {
		var message packet
		if err := wsjson.Read(ctx, conn, &message); err != nil {
			return
		}
		if message.Type == "share" {
			if err := emit(c.share(v, message.Enabled)); err != nil {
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

func (c *console) share(v *view, enabled bool) event {
	c.mu.Lock()
	defer c.mu.Unlock()
	if enabled && v.share == "" {
		v.share = rand.Text()
		c.shares[v.share] = v
	}
	if !enabled {
		delete(c.shares, v.share)
		v.share = ""
	}
	return event{Type: "shared", Reference: v.share}
}

func (c *console) inspect(ctx context.Context, kind, reference string) (observation, error) {
	unavailable := refused("the live share is unavailable for this workspace")
	invocation, err := pluginmcp.InvocationFromContext(ctx)
	if err != nil || invocation.Origin != extension.Model {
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
	c.mu.Unlock()
	if v == nil || v.lifetime.Err() != nil || v.kind != kind || v.project != captured.Project || !os.SameFile(v.folder, folder) {
		return observation{}, unavailable
	}
	result, err := v.surface.observe(ctx)
	c.mu.Lock()
	current := c.shares[reference] == v && v.lifetime.Err() == nil
	c.mu.Unlock()
	if !current {
		return observation{}, unavailable
	}
	return result, err
}
