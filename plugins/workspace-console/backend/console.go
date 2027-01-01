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
	ticketTTL   = 30 * time.Second
	// maxChannels counts the connections together with the tickets for more.
	maxChannels = 64
	// A session has at most so many terminals of the person and of the agent.
	maxShells   = 8
	maxPrograms = 4
)

// terminal belongs to a session and runs on while nobody looks at it.
type terminal interface {
	identify() identity
	show(columns, rows int) (surface, error)
	// busy tells that a program runs in it.
	busy() bool
	close() error
}

type identity struct {
	id, session, directory string
	opened                 time.Time
}

func newIdentity(session, directory string) identity {
	return identity{id: strings.ToLower(rand.Text()[:8]), session: session, directory: directory, opened: time.Now()}
}

func (i identity) identify() identity { return i }

// place is where a session works.
type place struct {
	session, project, directory string
	folder                      os.FileInfo
}

type target struct {
	place
	// terminal is what the view shows. Without one, it opens a browser.
	terminal terminal
}

type ticket struct {
	target
	origin  string
	expires time.Time
}

// surface is what one client sees. Its stream begins with what there is and then
// tells that the client is ready.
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
}

type console struct {
	ctx    context.Context
	data   string
	chrome string
	db     framesqlite.Database
	// announce tells the clients that the list of terminals changed.
	announce func()

	mu         sync.Mutex
	server     *http.Server
	address    string
	serverDone chan error
	tickets    map[string]ticket
	connected  int
	terminals  map[string]terminal
	// shares are the browser pages that the agent may read.
	shares map[string]*view
	// work is everything that close has to wait for.
	work sync.WaitGroup
}

var errShuttingDown = refused("the workspace console is shutting down")

func refused(message string) error {
	return &frame.Refusal{Code: "workspace_console_unavailable", Message: message}
}

func newConsole(ctx context.Context, data, chrome string, db framesqlite.Database, announce func()) *console {
	return &console{
		ctx: ctx, data: data, chrome: chrome, db: db, announce: announce,
		tickets: make(map[string]ticket), terminals: make(map[string]terminal), shares: make(map[string]*view),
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

// locate checks that the client still has the workspace of the session in view.
func locate(ctx context.Context, runtime *runtimeclient.Client, sessionID, project, directory string) (place, error) {
	if runtime == nil {
		return place{}, refused("connect the workspace console to runtime first")
	}
	session, err := runtime.GetSession(ctx, protocol.GetSessionRequest{SessionID: sessionID})
	if err != nil {
		return place{}, err
	}
	if session.ProjectID != project || session.WorkspaceID == "" {
		return place{}, refused("the session no longer belongs to the selected project and workspace")
	}
	workspace, err := runtime.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRoot, RootID: session.WorkspaceID}})
	if err != nil {
		return place{}, err
	}
	if workspace.State != protocol.WorkspaceReady || !filepath.IsAbs(directory) || directory != workspace.Root.HostPath {
		return place{}, refused("the selected directory is not the session workspace")
	}
	folder, err := os.Stat(directory)
	if err != nil || !folder.IsDir() {
		return place{}, refused("the current workspace directory is unavailable on the runtime host")
	}
	return place{session: session.ID, project: session.ProjectID, directory: directory, folder: folder}, nil
}

func (c *console) prepare(ctx context.Context, runtime *runtimeclient.Client, in contract.ChannelRequest) (contract.ChannelAddress, error) {
	var empty contract.ChannelAddress
	if _, valid := localOrigin(in.Origin); !valid {
		return empty, refused("open the console from the desktop app or the local Flame web app")
	}
	at, err := locate(ctx, runtime, in.SessionID, in.Project, in.Directory)
	if err != nil {
		return empty, err
	}
	scope := target{place: at}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return empty, errShuttingDown
	}
	if in.Terminal != "" {
		shown, open := c.terminals[in.Terminal]
		if !open || shown.identify().session != at.session {
			return empty, refused("this terminal is closed")
		}
		scope.terminal = shown
	}
	now := time.Now()
	for key, pending := range c.tickets {
		if !pending.expires.After(now) {
			delete(c.tickets, key)
		}
	}
	if len(c.tickets)+c.connected >= maxChannels {
		return empty, refused("close a terminal or browser before opening another")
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
	server, open := c.server, slices.Collect(maps.Values(c.terminals))
	clear(c.terminals)
	c.mu.Unlock()
	for _, t := range open {
		c.work.Go(func() { _ = t.close() })
	}
	if server == nil {
		c.work.Wait()
		return nil
	}
	err := server.Close()
	c.work.Wait()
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
	c.connected++
	c.work.Add(1)
	return &view{target: t.target}, host
}

func (c *console) release(v *view) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connected--
	delete(c.shares, v.share)
	c.work.Done()
}

func (v *view) currentDocument() uint64 {
	if b, ok := v.surface.(*browser); ok {
		return b.chrome.document.Load()
	}
	return 0
}

// share lets the agent read the page in a browser until the page changes.
func (c *console) share(v *view, request packet) event {
	c.mu.Lock()
	defer c.mu.Unlock()
	document := v.currentDocument()
	if request.Enabled && (document == 0 || request.Document != document) {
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

// sharedPage reads the page that a person shares with the model, unless sharing
// ends meanwhile.
func (c *console) sharedPage(ctx context.Context, reference string) (observation, error) {
	var none observation
	unavailable := refused("there is no page shared by this name in the workspace")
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
	if v == nil || v.lifetime.Err() != nil || v.session != execution.SessionID || v.project != execution.Project || !os.SameFile(v.folder, folder) {
		return none, unavailable
	}
	result, err := v.surface.(*browser).observe(ctx)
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
		return nil, errShuttingDown
	}
	var replaced string
	if open := openedLocked[*program](c, execution.SessionID); len(open) >= maxPrograms {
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
	delete(c.terminals, replaced)
	c.terminals[p.id] = p
	c.work.Go(func() {
		// The call that opened it may still wait for the program.
		c.announce()
		<-p.ended
		c.announce()
	})
	return p, nil
}

// open prepares a terminal for the person. Its shell starts once somebody looks
// at it, in the size of their window.
func (c *console) open(ctx context.Context, runtime *runtimeclient.Client, in contract.OpenRequest) (contract.OpenResult, error) {
	at, err := locate(ctx, runtime, in.SessionID, in.Project, in.Directory)
	if err != nil {
		return contract.OpenResult{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return contract.OpenResult{}, errShuttingDown
	}
	open, number := openedLocked[*shell](c, at.session), 1
	if len(open) >= maxShells {
		return contract.OpenResult{}, &frame.Refusal{Code: "too_many_terminals", Message: "close a terminal before opening another"}
	}
	if len(open) > 0 {
		number = open[len(open)-1].number + 1
	}
	s := newShell(newIdentity(at.session, at.directory), number)
	c.terminals[s.id] = s
	c.work.Go(func() {
		for open := true; open; {
			c.announce()
			select {
			case <-s.news:
			case <-s.over:
				open = false
			}
		}
		if err := c.end(s.id); err != nil {
			slog.Warn("workspace console: release a terminal", "error", err)
		}
		c.announce()
	})
	return contract.OpenResult{Terminal: s.id}, nil
}

// openedLocked returns the terminals of one kind in the order in which they
// were opened, of one session or of all without one.
func openedLocked[T terminal](c *console, session string) []T {
	var open []T
	for _, t := range c.terminals {
		if t, ok := t.(T); ok && (session == "" || t.identify().session == session) {
			open = append(open, t)
		}
	}
	slices.SortFunc(open, func(a, b T) int { return a.identify().opened.Compare(b.identify().opened) })
	return open
}

func (c *console) find(id string) terminal {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.terminals[id]
}

func (c *console) list(session string) contract.TerminalList {
	c.mu.Lock()
	defer c.mu.Unlock()
	list := contract.TerminalList{Terminals: []contract.AgentTerminal{}, Shells: []contract.Shell{}}
	for _, p := range openedLocked[*program](c, session) {
		list.Terminals = append(list.Terminals, p.describe())
	}
	for _, s := range openedLocked[*shell](c, session) {
		list.Shells = append(list.Shells, s.describe())
	}
	return list
}

// end closes a terminal, if there still is one of this name.
func (c *console) end(id string) error {
	c.mu.Lock()
	ended, open := c.terminals[id]
	delete(c.terminals, id)
	c.mu.Unlock()
	if !open {
		return nil
	}
	return ended.close()
}
