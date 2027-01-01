package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

const (
	channelPath = "/workspace/"
	maxViews    = 8
	maxTickets  = 32
	maxPrograms = 4
	ticketTTL   = 30 * time.Second
)

type target struct {
	session, project, directory string
	kind                        contract.Surface
	folder                      os.FileInfo
	// program is the terminal of the agent that a person watches.
	program *program
}

// resumable tells that the surface belongs to its view alone, so a client that
// was cut off has to find the same one again.
func (t target) resumable() bool { return t.kind == contract.Terminal && t.program == nil }

type ticket struct {
	target
	origin  string
	expires time.Time
}

type surface interface {
	stream(context.Context, func(event) error)
	input(context.Context, packet) (event, error)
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
	data   string
	chrome string
	db     framesqlite.Database
	// announce tells the clients that the terminals of the agent changed.
	announce func()

	mu          sync.Mutex
	server      *http.Server
	address     string
	serverDone  chan error
	opening     int
	tickets     map[string]ticket
	views       map[string]*view
	shares      map[string]*view
	programs    map[string]*program
	connections sync.WaitGroup
}

func refused(message string) error {
	return &frame.Refusal{Code: "workspace_console_unavailable", Message: message}
}

func newConsole(ctx context.Context, data, chrome string, db framesqlite.Database, announce func()) *console {
	return &console{
		ctx: ctx, data: data, chrome: chrome, db: db, announce: announce,
		tickets: make(map[string]ticket), views: make(map[string]*view), shares: make(map[string]*view), programs: make(map[string]*program),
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
	if c.ctx.Err() != nil {
		return empty, refused("the workspace console is shutting down")
	}
	if in.Terminal != "" {
		scope.program = c.programs[in.Terminal]
		if scope.program == nil || scope.program.session != session.ID || in.Surface != contract.Terminal {
			return empty, refused("this terminal is closed")
		}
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
		if err := c.listenLocked(); err != nil {
			return empty, err
		}
	}
	id := rand.Text()
	c.tickets[id] = ticket{target: scope, origin: in.Origin, expires: now.Add(ticketTTL)}
	return contract.ChannelAddress{URL: "ws://" + c.address + channelPath + id}, nil
}

func (c *console) listenLocked() error {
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
	// The activation has canceled c.ctx. Join any claim that got past
	// cancellation before waiting for its WebSocket to release the surface.
	c.mu.Lock()
	server, programs := c.server, slices.Collect(maps.Values(c.programs))
	clear(c.programs)
	c.mu.Unlock()
	for _, p := range programs {
		c.connections.Go(func() { _ = p.close() })
	}
	if server == nil {
		c.connections.Wait()
		return nil
	}
	err := server.Close()
	c.connections.Wait()
	return errors.Join(err, <-c.serverDone)
}

func (c *console) claim(request *http.Request) (*view, string) {
	origins := request.Header.Values("Origin")
	// The request target is the ticket's path alone, without a query or another host.
	id, addressed := strings.CutPrefix(request.RequestURI, channelPath)
	if !addressed || request.RequestURI != request.URL.Path || request.Method != http.MethodGet || len(origins) != 1 {
		return nil, ""
	}
	host, valid := localOrigin(origins[0])
	if !valid {
		return nil, ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil || request.Host != c.address {
		return nil, ""
	}
	t, found := c.tickets[id]
	if !found || t.origin != origins[0] || !t.expires.After(time.Now()) {
		return nil, ""
	}
	delete(c.tickets, id)
	c.opening++
	c.connections.Add(1)
	return &view{target: t.target, origin: t.origin}, host
}

// A reconnect token stays on the local socket. It is never a Runtime command
// argument, a share reference or an address in the browser history.
func (c *console) admit(v *view, first packet) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return reject(surfaceUnavailable, "workspace console is shutting down")
	}
	if first.Resume != "" {
		previous := c.views[first.Resume]
		if previous == nil || previous.detached == nil || !v.resumable() || previous.session != v.session ||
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
			slog.WarnContext(c.ctx, "workspace console: release detached terminal", "error", err)
		}
	})
}

func (v *view) currentDocument() uint64 {
	if b, ok := v.surface.(*browser); ok {
		return b.chrome.document.Load()
	}
	return 0
}

func (c *console) share(v *view, request packet) event {
	if v.program != nil {
		return problem(errInvalidPacket)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	document := v.currentDocument()
	if request.Enabled && v.kind == contract.Browser && (document == 0 || request.Document != document) {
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
	return event{Type: eventShared, Reference: v.share, Document: document}
}

// shared reads what a person shares with the model, unless sharing ends
// meanwhile.
func shared[R any](ctx context.Context, c *console, kind contract.Surface, reference string, read func(surface) (R, error)) (R, error) {
	var none R
	unavailable := refused("there is nothing open or shared by this name in the workspace")
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || invocation.Origin != extension.Model {
		return none, unavailable
	}
	execution, err := pluginsdk.ExecutionFrom(ctx)
	if err != nil {
		return none, unavailable
	}
	folder, err := os.Stat(execution.CWD)
	if err != nil {
		return none, unavailable
	}
	c.mu.Lock()
	v := c.shares[reference]
	if v != nil && v.sharedDocument != v.currentDocument() {
		v = nil
	}
	c.mu.Unlock()
	if v == nil || v.lifetime.Err() != nil || v.kind != kind || v.session != execution.SessionID || v.project != execution.Project || !os.SameFile(v.folder, folder) {
		return none, unavailable
	}
	result, err := read(v.surface)
	c.mu.Lock()
	current := c.shares[reference] == v && v.lifetime.Err() == nil && v.sharedDocument == v.currentDocument()
	c.mu.Unlock()
	if !current {
		return none, unavailable
	}
	return result, err
}

// start opens a terminal for the session that calls. A finished one makes room
// for it, the oldest first.
func (c *console) start(ctx context.Context, command string) (*program, error) {
	execution, err := pluginsdk.ExecutionFrom(ctx)
	if err != nil {
		return nil, err
	}
	if execution.CWD != execution.Workspace {
		return nil, refused("terminals are not available in an isolated copy of the workspace; use shell")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return nil, refused("the workspace console is shutting down")
	}
	var replaced string
	if open := c.openedLocked(execution.SessionID); len(open) >= maxPrograms {
		finished := slices.IndexFunc(open, func(p *program) bool { return !p.running() })
		if finished < 0 {
			names := make([]string, len(open))
			for i, p := range open {
				names[i] = p.id + " (" + p.command + ")"
			}
			return nil, refused("close one of the open terminals first: " + strings.Join(names, ", "))
		}
		replaced = open[finished].id
	}
	p, err := startProgram(execution.SessionID, execution.CWD, command)
	if err != nil {
		return nil, err
	}
	delete(c.programs, replaced)
	c.programs[p.id] = p
	c.connections.Go(func() {
		// The call that opened it may still wait for the program.
		c.announce()
		<-p.ended
		if c.ctx.Err() == nil {
			c.announce()
		}
	})
	return p, nil
}

// openedLocked returns the terminals of one session, or of all without one.
func (c *console) openedLocked(session string) []*program {
	var open []*program
	for _, p := range c.programs {
		if session == "" || p.session == session {
			open = append(open, p)
		}
	}
	slices.SortFunc(open, func(a, b *program) int { return a.opened.Compare(b.opened) })
	return open
}

func (c *console) find(id string) *program {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.programs[id]
}

// opened finds a terminal of the session that calls.
func (c *console) opened(ctx context.Context, id string) (*program, error) {
	execution, err := pluginsdk.ExecutionFrom(ctx)
	if err != nil {
		return nil, err
	}
	if p := c.find(id); p != nil && p.session == execution.SessionID {
		return p, nil
	}
	return nil, refused("this session has no terminal " + id)
}

func (c *console) list(session string) contract.TerminalList {
	c.mu.Lock()
	defer c.mu.Unlock()
	list := contract.TerminalList{Terminals: []contract.AgentTerminal{}}
	for _, p := range c.openedLocked(session) {
		list.Terminals = append(list.Terminals, p.describe())
	}
	return list
}

func (c *console) end(p *program) error {
	c.mu.Lock()
	delete(c.programs, p.id)
	c.mu.Unlock()
	return p.close()
}
