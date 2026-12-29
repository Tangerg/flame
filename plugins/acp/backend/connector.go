package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/flame/plugins/acp/internal/wire"
	"github.com/Tangerg/flame/sdk/go/environment"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	"github.com/google/uuid"
)

type connector struct {
	ctx      context.Context
	stop     context.CancelFunc
	db       framesqlite.Database
	machine  string
	profiles map[string]agentProfile
	// requests admits one request at a time that may start an agent or that asks
	// it for sessions. These can take long, so turns do not wait for them.
	requests sync.Mutex
	// mu guards what is live, so that nobody reads it apart from what is stored.
	// It is locked before a transaction starts.
	mu     sync.Mutex
	client *acp.Client
	links  map[agentTarget]*agentLink
	joined sync.WaitGroup
	// changed holds at most one notice, which covers everything before it.
	changed chan struct{}
}

type agentTarget struct {
	agent string
	cwd   string
}

type agentLink struct {
	conn         *acp.ClientConn
	program      agentProgram
	capabilities wire.Capabilities
	name         string
	signIn       string
	closed       atomic.Bool
	bound        map[acp.SessionID]*attachedSession
}

// attachedSession has no handle while the agent restores it.
type attachedSession struct {
	id     string
	handle *acp.ClientSession
	// unsaved and title are what the agent reported since the session was stored.
	unsaved   []entry
	title     string
	turn      *turnHandle
	questions []*question
}

func openConnector(ctx context.Context, database string, profiles map[string]agentProfile) (*connector, error) {
	machine, err := os.Hostname()
	if err != nil || machine == "" {
		return nil, errors.New("acp: could not identify the execution machine")
	}
	db, err := framesqlite.OpenSchema(ctx, database, []string{pluginstorage.CommandsSchema, sessionSchema, historySchema})
	if err != nil {
		return nil, err
	}
	life, stop := context.WithCancel(ctx)
	c := &connector{
		ctx: life, stop: stop, db: db, machine: machine, profiles: profiles,
		links: make(map[agentTarget]*agentLink), changed: make(chan struct{}, 1),
	}
	c.client, err = acp.NewClient(&acp.ClientConfig{
		Info:          &acp.Implementation{Name: "Flame", Version: "1"},
		SessionUpdate: c.onUpdate, RequestPermission: c.onPermission,
		// Agents replay a whole session at once, and a full queue ends the connection.
		Limits: acp.Limits{QueuedDeliveries: 1 << 16},
	})
	if err != nil {
		stop()
		return nil, errors.Join(err, db.Close())
	}
	return c, nil
}

func (c *connector) close() error {
	c.stop()
	c.mu.Lock()
	links := make([]*agentLink, 0, len(c.links))
	for _, link := range c.links {
		links = append(links, link)
	}
	c.mu.Unlock()
	var err error
	for _, link := range links {
		err = errors.Join(err, link.conn.Close())
	}
	c.joined.Wait()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveReportsLocked(context.WithoutCancel(c.ctx))
	return errors.Join(err, c.db.Close())
}

func (c *connector) connect(ctx context.Context, target agentTarget, program agentProgram) (*agentLink, error) {
	c.mu.Lock()
	previous := c.links[target]
	c.mu.Unlock()
	if previous != nil && !previous.closed.Load() {
		return previous, nil
	}
	cmd := exec.Command(program.path, program.Args...)
	cmd.Dir = target.cwd
	cmd.Env = environment.Account(os.Environ())
	cmd.Stderr = os.Stderr
	ready, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	link := &agentLink{program: program, bound: make(map[acp.SessionID]*attachedSession)}
	connection, err := c.client.Connect(ready, acp.NewCommandTransport(&acp.CommandConfig{Command: cmd}))
	if err != nil {
		return nil, refuse(agentUnavailable, "the agent did not start: "+err.Error())
	}
	negotiated := connection.Negotiated()
	info, _ := negotiated.AgentInfo.Get()
	mismatch := ""
	switch {
	case program.NativeName != "" && !strings.EqualFold(info.Name, program.NativeName):
		mismatch = "the ACP executable reported a different agent identity"
	case program.Version != "" && info.Version != program.Version:
		mismatch = "the ACP executable reported a different pinned version"
	}
	if mismatch != "" {
		if err := connection.Close(); err != nil {
			slog.WarnContext(ctx, "ACP connection did not close", "agent", program.ID, "error", err)
		}
		return nil, refuse(agentChanged, mismatch)
	}
	_, list := negotiated.AgentCapabilities.SessionCapabilities.List.Get()
	_, resume := negotiated.AgentCapabilities.SessionCapabilities.Resume.Get()
	link.conn, link.name = connection, strings.TrimSpace(info.Name+" "+info.Version)
	if link.name == "" {
		link.name = program.Name
	}
	link.capabilities = wire.Capabilities{
		List: list, Load: negotiated.AgentCapabilities.LoadSession, Resume: resume,
	}
	link.signIn = signInAdvice(negotiated.AuthMethods)
	c.mu.Lock()
	c.links[target] = link
	c.mu.Unlock()
	c.goLive(func() {
		if err := connection.Wait(); err != nil && c.ctx.Err() == nil {
			slog.WarnContext(c.ctx, "ACP connection ended", "agent", program.ID, "error", err)
		}
		link.closed.Store(true)
		c.announce()
	})
	return link, nil
}

func (c *connector) goLive(action func()) { c.joined.Go(action) }

func (c *connector) announce() {
	select {
	case c.changed <- struct{}{}:
	default:
	}
}

func physicalWorkspace(path string) (string, error) {
	if !filepath.IsAbs(path) || len(path) > 4096 {
		return "", refuse(workspaceUnavailable, "select an absolute workspace path")
	}
	physical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", refuse(workspaceUnavailable, "the workspace is unavailable")
	}
	info, err := os.Stat(physical)
	if err != nil || !info.IsDir() {
		return "", refuse(workspaceUnavailable, "the workspace is unavailable")
	}
	return physical, nil
}

func validNativeID(value string) bool {
	return value != "" && len(value) <= 256 && !strings.ContainsFunc(value, unicode.IsControl)
}

func (c *connector) attach(ctx context.Context, agent, path string) (*agentLink, string, error) {
	cwd, err := physicalWorkspace(path)
	if err != nil {
		return nil, "", err
	}
	target := agentTarget{agentID(agent), cwd}
	program, err := c.program(target)
	if err != nil {
		return nil, "", err
	}
	link, err := c.connect(ctx, target, program)
	return link, cwd, err
}

func (c *connector) list(ctx context.Context, in wire.ListRequest) (wire.NativeSessions, error) {
	c.requests.Lock()
	defer c.requests.Unlock()
	link, cwd, err := c.attach(ctx, in.AgentID, in.CWD)
	if err != nil {
		return wire.NativeSessions{}, err
	}
	return c.listConnected(ctx, link, cwd, in.Cursor)
}

func (c *connector) listConnected(ctx context.Context, link *agentLink, cwd, cursor string) (wire.NativeSessions, error) {
	out := wire.NativeSessions{Machine: c.machine, Agent: link.name, Capabilities: link.capabilities, Rows: []wire.NativeSession{}}
	if !link.capabilities.List {
		return out, nil
	}
	params := &acp.ListSessionsRequest{Cwd: acp.OptValue(cwd)}
	if cursor != "" {
		params.Cursor = acp.OptValue(cursor)
	}
	list, err := link.conn.ListSessions(ctx, params)
	if err != nil {
		return wire.NativeSessions{}, link.unavailable(err)
	}
	out.NextCursor, _ = list.NextCursor.Get()
	for _, row := range list.Sessions {
		physical, err := physicalWorkspace(row.Cwd)
		if err != nil || physical != cwd || !validNativeID(string(row.SessionID)) {
			continue
		}
		title, _ := row.Title.Get()
		listed := wire.NativeSession{ID: string(row.SessionID), CWD: cwd, Title: bounded(title, maximumTitleBytes)}
		if updated, known := row.UpdatedAt.Get(); known {
			if at, err := time.Parse(time.RFC3339, updated); err == nil {
				listed.UpdatedAt = &at
			}
		}
		out.Rows = append(out.Rows, listed)
	}
	return out, nil
}

// listedOrigin finds the session among those that the agent lists for the
// workspace.
func (c *connector) listedOrigin(ctx context.Context, link *agentLink, cwd, native string) (wire.NativeSession, error) {
	ctx, stop := context.WithTimeout(ctx, 15*time.Second)
	defer stop()
	var pages pagination.Traversal
	for {
		page, err := c.listConnected(ctx, link, cwd, pages.Cursor())
		if err != nil {
			return wire.NativeSession{}, err
		}
		for _, item := range page.Rows {
			if item.ID == native {
				return item, nil
			}
		}
		if page.NextCursor == "" {
			return wire.NativeSession{}, refuse(sessionUnavailable, "the agent did not list this native session in the chosen workspace")
		}
		if err := pages.Advance(page.NextCursor); err != nil {
			return wire.NativeSession{}, refuse(agentFailed, "list native sessions: "+err.Error())
		}
	}
}

func (c *connector) open(ctx context.Context, in wire.OpenRequest) (nativeSession, error) {
	var original nativeSession
	var err error
	target := agentTarget{agentID(in.AgentID), in.CWD}
	native := in.NativeID
	if in.ID != "" {
		if in.CWD != "" || in.NativeID != "" || in.AgentID != "" {
			return nativeSession{}, refuse(sessionUnavailable, "reopen a stored session by its original ID")
		}
		original, err = c.stored(ctx, in.ID)
		if err != nil {
			return nativeSession{}, err
		}
		target = agentTarget{original.AgentID, original.CWD}
		native = original.NativeID
	}
	if !validNativeID(native) {
		return nativeSession{}, refuse(sessionUnavailable, "select an existing native session")
	}
	target.cwd, err = physicalWorkspace(target.cwd)
	if err != nil {
		return nativeSession{}, err
	}
	if original.ID == "" {
		original, err = c.findSession(ctx, sessionID(c.machine, target.agent, native))
		if err != nil {
			return nativeSession{}, err
		}
	}
	program, err := c.program(target)
	if err != nil {
		return nativeSession{}, err
	}
	known := original.ID != ""
	if known && (original.Machine != c.machine || original.CWD != target.cwd) {
		return nativeSession{}, refuse(sessionUnavailable, "the original native session belongs to a different workspace")
	}
	if known && original.authority != program.authority {
		return nativeSession{}, refuse(agentChanged, "the original native session belongs to a different program")
	}
	link, err := c.connect(ctx, target, program)
	if err != nil {
		return nativeSession{}, err
	}
	if !known {
		original = newSession(c.machine, native, target.cwd, link)
		if link.capabilities.List {
			listed, err := c.listedOrigin(ctx, link, target.cwd, native)
			if err != nil {
				return nativeSession{}, err
			}
			original.Title = listed.Title
			if listed.UpdatedAt != nil {
				original.UpdatedAt = *listed.UpdatedAt
			}
		}
	}
	return c.restore(ctx, link, original, known, in.Mode)
}

func (c *connector) restore(ctx context.Context, link *agentLink, original nativeSession, known bool, mode string) (nativeSession, error) {
	if mode == "" {
		if link.capabilities.Load {
			mode = wire.ModeLoad
		} else {
			mode = wire.ModeResume
		}
	}
	if !(mode == wire.ModeLoad && link.capabilities.Load || mode == wire.ModeResume && link.capabilities.Resume) {
		return nativeSession{}, refuse(sessionUnavailable, "the ACP agent did not advertise this restore operation")
	}
	key := acp.SessionID(original.NativeID)
	c.mu.Lock()
	if bound := link.bound[key]; bound != nil {
		defer c.mu.Unlock()
		original.compareWith(bound)
		return original, nil
	}
	bound := &attachedSession{id: original.ID}
	link.bound[key] = bound
	c.mu.Unlock()

	var handle *acp.ClientSession
	var err error
	if mode == wire.ModeLoad {
		handle, _, err = link.conn.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: key, Cwd: original.CWD, MCPServers: []acp.MCPServer{}})
	} else {
		handle, _, err = link.conn.ResumeSession(ctx, &acp.ResumeSessionRequest{SessionID: key, Cwd: original.CWD, MCPServers: []acp.MCPServer{}})
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		delete(link.bound, key)
		return nativeSession{}, link.unavailable(err)
	}
	restored := original
	err = c.db.RunInTx(ctx, func(ctx context.Context) error {
		if known {
			var err error
			if restored, err = c.stored(ctx, original.ID); err != nil {
				return err
			}
		} else if err := c.registerSession(ctx, restored); err != nil {
			return err
		}
		if mode == wire.ModeLoad {
			if err := c.forgetHistory(ctx, restored.ID); err != nil {
				return err
			}
		}
		if err := c.record(ctx, restored.ID, bound.unsaved...); err != nil {
			return err
		}
		restored.Title = cmp.Or(bound.title, restored.Title, firstPrompt(bound.unsaved))
		restored.compareWith(bound)
		return c.saveState(ctx, restored)
	})
	if err != nil {
		delete(link.bound, key)
		return nativeSession{}, err
	}
	bound.unsaved, bound.title, bound.handle = nil, "", handle
	return restored, nil
}

func firstPrompt(replay []entry) string {
	for _, replayed := range replay {
		if replayed.Kind == wire.UserMessage {
			return titleFrom(replayed.Text)
		}
	}
	return ""
}

func (c *connector) registered(ctx context.Context) (wire.RegisteredSessions, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	values, err := c.latestSessions(ctx)
	if err != nil {
		return wire.RegisteredSessions{}, err
	}
	out := wire.RegisteredSessions{Sessions: make([]wire.SessionSummary, 0, len(values))}
	for _, value := range values {
		_, bound := c.liveLocked(value)
		value.compareWith(bound)
		out.Sessions = append(out.Sessions, value.summary(bound))
	}
	return out, nil
}

func (c *connector) get(ctx context.Context, req wire.SessionRequest) (wire.Session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	value, bound, err := c.currentLocked(ctx, req.ID)
	if err != nil {
		return wire.Session{}, err
	}
	events, err := c.history(ctx, value.ID)
	if err != nil {
		return wire.Session{}, err
	}
	out := wire.Session{SessionSummary: value.summary(bound), Permissions: []wire.PermissionRequest{}, Events: events}
	if link, _ := c.liveLocked(value); link != nil {
		out.Capabilities = &link.capabilities
	}
	if bound != nil {
		for _, asked := range bound.questions {
			out.Permissions = append(out.Permissions, asked.PermissionRequest)
		}
	}
	return out, nil
}

// currentLocked is a stored session as its connection knows it.
func (c *connector) currentLocked(ctx context.Context, id string) (nativeSession, *attachedSession, error) {
	value, err := c.stored(ctx, id)
	if err != nil {
		return value, nil, err
	}
	_, bound := c.liveLocked(value)
	value.compareWith(bound)
	return value, bound, nil
}

// compareWith finds a turn that was running when its connection was lost.
func (s *nativeSession) compareWith(bound *attachedSession) {
	if s.Turn != nil && s.Turn.Status == wire.TurnRunning &&
		(bound == nil || bound.turn == nil || bound.turn.id != s.Turn.ID) {
		s.Turn.Status = wire.TurnUnconfirmed
	}
}

func (s *nativeSession) summary(bound *attachedSession) wire.SessionSummary {
	return wire.SessionSummary{
		SessionOrigin: s.SessionOrigin, SessionState: s.SessionState,
		Connected: bound != nil, Waiting: bound != nil && len(bound.questions) != 0,
	}
}

func (s *nativeSession) receipt() wire.SessionReceipt {
	return wire.SessionReceipt{ID: s.ID, Turn: s.Turn}
}

// liveLocked finds what a stored session has open. The ACP handle is a lease on
// one connection.
func (c *connector) liveLocked(value nativeSession) (*agentLink, *attachedSession) {
	link := c.links[agentTarget{value.AgentID, value.CWD}]
	if link == nil || link.closed.Load() || value.Machine != c.machine || value.authority != link.program.authority {
		return nil, nil
	}
	bound := link.bound[acp.SessionID(value.NativeID)]
	if bound == nil || bound.id != value.ID || bound.handle == nil {
		return link, nil
	}
	return link, bound
}

func (c *connector) nativeBindingLocked(connection *acp.ClientConn, native acp.SessionID) *attachedSession {
	for _, link := range c.links {
		if link.conn == connection && !link.closed.Load() {
			return link.bound[native]
		}
	}
	return nil
}

// creation is a session that an agent created with its first message. Storing it
// completes it, and attaching it then starts its turn.
type creation struct {
	session nativeSession
	store   func(context.Context) error
	attach  func()
}

func (c *connector) create(ctx context.Context, link *agentLink, cwd, text string) (creation, error) {
	handle, _, err := link.conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: cwd, MCPServers: []acp.MCPServer{}})
	if err != nil {
		return creation{}, cmp.Or(link.refusal(err), unusableCreation(err))
	}
	native := string(handle.ID())
	if !validNativeID(native) {
		return creation{}, unusableCreation(errors.New("the answer has no session ID"))
	}
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	original, err := c.findSession(settle, sessionID(c.machine, link.program.ID, native))
	if err != nil {
		return creation{}, unusableCreation(err)
	}
	if original.ID != "" {
		return creation{}, unusableCreation(errors.New("the answer names a session that already existed"))
	}
	value := newSession(c.machine, native, cwd, link)
	bound := &attachedSession{id: value.ID, handle: handle}
	first := c.begin(value, bound, uuid.NewString(), text)
	return creation{
		session: first.session,
		store: func(ctx context.Context) error {
			if err := c.registerSession(ctx, first.session); err != nil {
				return err
			}
			return c.record(ctx, first.session.ID, first.observed...)
		},
		attach: func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			link.bound[handle.ID()] = bound
			first.effect()
		},
	}, nil
}

// unusableCreation ends a request that the agent left without a usable answer,
// because it may have created a session nevertheless.
func unusableCreation(cause error) error {
	return &pluginsdk.Unconfirmed{Message: "acp: the agent may have created a session without a usable answer: " + cause.Error()}
}
