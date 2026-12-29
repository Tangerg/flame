package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/flame/plugins/acp/internal/wire"
	"github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/environment"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/procgroup"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	"github.com/google/uuid"
)

type connector struct {
	ctx      context.Context
	runtime  *client.Client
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
	agent     string
	workspace string
}

type agentLink struct {
	conn         *acp.ClientConn
	root         protocol.Root
	program      agentProgram
	capabilities wire.Capabilities
	name         string
	signIn       string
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

func openConnector(ctx context.Context, data string, profiles map[string]agentProfile, setup backend.Setup) (*connector, error) {
	if setup.Runtime == nil {
		return nil, errors.New("acp: native sessions require a Runtime workspace")
	}

	machine, err := os.Hostname()
	if err != nil || machine == "" {
		return nil, errors.New("acp: could not identify the execution machine")
	}
	db, err := framesqlite.OpenSchema(ctx, filepath.Join(data, "acp.db"), []string{pluginstorage.CommandsSchema, sessionSchema, historySchema})
	if err != nil {
		return nil, fmt.Errorf("acp: could not open the database in %q: %w. If the schema differs, stop Runtime and move this whole folder aside", data, err)
	}
	c := &connector{
		ctx: setup.Lifetime.Context(), runtime: setup.Runtime, db: db, machine: machine, profiles: profiles,
		links: make(map[agentTarget]*agentLink), changed: make(chan struct{}, 1),
	}
	c.client, err = acp.NewClient(&acp.ClientConfig{
		Info:          &acp.Implementation{Name: "Flame", Version: "1"},
		SessionUpdate: c.onUpdate, RequestPermission: c.onPermission,
		// Agents replay a whole session at once, and a full queue ends the connection.
		Limits: acp.Limits{QueuedDeliveries: 1 << 16},
	})
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return c, nil
}

func (c *connector) close() error {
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
	return errors.Join(err, c.db.Close())
}

func (c *connector) connect(ctx context.Context, agent string, root protocol.Root, authority string) (*agentLink, error) {
	target := agentTarget{agent, root.ID}
	c.mu.Lock()
	previous := c.links[target]
	c.mu.Unlock()
	var program agentProgram
	if previous != nil {
		program = previous.program
	} else {
		var err error
		program, err = c.program(agent)
		if err != nil {
			return nil, err
		}
	}
	if authority != "" && authority != program.authority {
		return nil, refuse(agentChanged, "the original native session belongs to a different program")
	}
	if previous != nil {
		return previous, nil
	}
	cmd := exec.Command(program.path, program.Args...)
	cmd.Dir = root.HostPath
	cmd.Env = environment.Account(os.Environ())
	cmd.Stderr = os.Stderr
	// The transport reaps its direct child. Helpers belong to the same link,
	// even if the handshake never completes.
	stop := procgroup.Prepare(cmd)
	ready, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	link := &agentLink{root: root, program: program, bound: make(map[acp.SessionID]*attachedSession)}
	connection, err := c.client.Connect(ready, acp.NewCommandTransport(&acp.CommandConfig{Command: cmd}))
	if err != nil {
		return nil, refuse(agentUnavailable, "the agent did not start: "+errors.Join(err, stop()).Error())
	}
	negotiated := connection.Negotiated()
	info, _ := negotiated.AgentInfo.Get()
	var admission error
	switch {
	case program.NativeName != "" && !strings.EqualFold(info.Name, program.NativeName):
		admission = refuse(agentChanged, "the ACP executable reported a different agent identity")
	case program.Version != "" && info.Version != program.Version:
		admission = refuse(agentChanged, "the ACP executable reported a different pinned version")
	default:
		// Starting and negotiating with an agent can outlive the directory it was given.
		_, admission = c.originalRoot(ctx, root.ID)
	}
	if admission != nil {
		if err := errors.Join(connection.Close(), stop()); err != nil {
			slog.WarnContext(ctx, "ACP connection did not close", "agent", program.ID, "error", err)
		}
		return nil, admission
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
	c.joined.Go(func() {
		err := connection.Wait()
		if errors.Is(err, context.Canceled) && c.ctx.Err() != nil {
			err = nil
		}
		if err := errors.Join(err, stop()); err != nil {
			slog.WarnContext(c.ctx, "ACP connection ended", "agent", program.ID, "error", err)
		}
		c.mu.Lock()
		c.saveReportsLocked(context.WithoutCancel(c.ctx))
		delete(c.links, target)
		c.mu.Unlock()
		c.announce()
	})
	return link, nil
}

func (c *connector) announce() {
	select {
	case c.changed <- struct{}{}:
	default:
	}
}

func (c *connector) resolve(ctx context.Context, locator protocol.Locator) (protocol.Root, error) {
	if locator.Kind != protocol.LocatorHostPath && locator.Kind != protocol.LocatorRoot {
		return protocol.Root{}, refuse(workspaceUnavailable, "select an explicit workspace or folder")
	}
	workspace, err := c.runtime.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: locator})
	if err != nil {
		switch {
		case errors.Is(err, protocol.ErrWorkspaceUnavailable), errors.Is(err, protocol.ErrWorkspaceChanged), errors.Is(err, protocol.ErrPathForbidden), errors.Is(err, protocol.ErrInvalidParams):
			return protocol.Root{}, refuse(workspaceUnavailable, "the workspace is unavailable")
		default:
			return protocol.Root{}, err
		}
	}
	if workspace.State != protocol.WorkspaceReady || workspace.Root.HostPath == "" {
		return protocol.Root{}, refuse(workspaceUnavailable, "the workspace is unavailable")
	}
	return workspace.Root, nil
}

func (c *connector) originalRoot(ctx context.Context, id string) (protocol.Root, error) {
	return c.resolve(ctx, protocol.Locator{Kind: protocol.LocatorRoot, RootID: id})
}

func validNativeID(value string) bool {
	return value != "" && len(value) <= 256 && !strings.ContainsFunc(value, unicode.IsControl)
}

func (c *connector) list(ctx context.Context, in wire.ListRequest) (wire.NativeSessions, error) {
	c.requests.Lock()
	defer c.requests.Unlock()
	root, err := c.resolve(ctx, in.Locator)
	if err != nil {
		return wire.NativeSessions{}, err
	}

	// The agent's cursor belongs to the program and workspace that returned it.
	agent := agentID(in.AgentID)
	filters := []string{agent, root.ID}
	var authority, cursor string
	if in.Cursor != "" {
		key, err := pagination.Decode(in.Cursor, wire.List, filters)
		if err != nil || len(key) != 2 || key[0] == "" || key[1] == "" {
			return wire.NativeSessions{}, refuse(workspaceUnavailable, "the original list is unavailable for this agent and workspace")
		}
		authority, cursor = key[0], key[1]
	}
	link, err := c.connect(ctx, agent, root, authority)
	if err != nil {
		return wire.NativeSessions{}, err
	}
	page, err := c.listConnected(ctx, link, cursor)
	if err != nil || page.NextCursor == "" {
		return page, err
	}
	page.NextCursor, err = pagination.Encode(wire.List, filters, []string{link.program.authority, page.NextCursor})
	if err != nil {
		return wire.NativeSessions{}, refuse(agentFailed, "list native sessions: "+err.Error())
	}
	return page, nil
}

func (c *connector) listConnected(ctx context.Context, link *agentLink, cursor string) (wire.NativeSessions, error) {
	out := wire.NativeSessions{WorkspaceID: link.root.ID, Machine: c.machine, Agent: link.name, Capabilities: link.capabilities, Rows: []wire.NativeSession{}}
	if !link.capabilities.List {
		return out, nil
	}
	params := &acp.ListSessionsRequest{Cwd: acp.OptValue(link.root.HostPath)}
	if cursor != "" {
		params.Cursor = acp.OptValue(cursor)
	}
	list, err := link.conn.ListSessions(ctx, params)
	if err != nil {
		return wire.NativeSessions{}, link.unavailable(err)
	}
	out.NextCursor, _ = list.NextCursor.Get()
	for _, row := range list.Sessions {
		physical, err := filesystem.CanonicalDirectory(row.Cwd)
		if err != nil || physical != link.root.HostPath || !validNativeID(string(row.SessionID)) {
			continue
		}
		title, _ := row.Title.Get()
		listed := wire.NativeSession{ID: string(row.SessionID), Title: bounded(title, maximumTitleBytes)}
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
func (c *connector) listedOrigin(ctx context.Context, link *agentLink, native string) (wire.NativeSession, error) {
	ctx, stop := context.WithTimeout(ctx, 15*time.Second)
	defer stop()
	var pages pagination.Traversal
	for {
		page, err := c.listConnected(ctx, link, pages.Cursor())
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
	agent, workspace, native := agentID(in.AgentID), in.WorkspaceID, in.NativeID
	if in.ID != "" {
		if in.WorkspaceID != "" || in.NativeID != "" || in.AgentID != "" {
			return nativeSession{}, refuse(sessionUnavailable, "reopen a stored session by its original ID")
		}
		original, err = c.stored(ctx, in.ID)
		if err != nil {
			return nativeSession{}, err
		}
		agent, workspace, native = original.AgentID, original.WorkspaceID, original.NativeID
	} else {
		if workspace == "" || !validNativeID(native) {
			return nativeSession{}, refuse(sessionUnavailable, "select an existing native session and workspace")
		}
		original, err = c.findSession(ctx, sessionID(c.machine, agent, native))
		if err != nil {
			return nativeSession{}, err
		}
	}
	known := original.ID != ""
	if known && (original.Machine != c.machine || original.WorkspaceID != workspace) {
		return nativeSession{}, refuse(sessionUnavailable, "the original native session belongs to a different workspace")
	}
	root, err := c.originalRoot(ctx, workspace)
	if err != nil {
		return nativeSession{}, err
	}
	link, err := c.connect(ctx, agent, root, original.authority)
	if err != nil {
		return nativeSession{}, err
	}
	if !known {
		original = newSession(c.machine, native, link)
		if link.capabilities.List {
			listed, err := c.listedOrigin(ctx, link, native)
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
		handle, _, err = link.conn.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: key, Cwd: link.root.HostPath, MCPServers: []acp.MCPServer{}})
	} else {
		handle, _, err = link.conn.ResumeSession(ctx, &acp.ResumeSessionRequest{SessionID: key, Cwd: link.root.HostPath, MCPServers: []acp.MCPServer{}})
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
	value, link, bound, err := c.currentLocked(ctx, req.ID)
	if err != nil {
		return wire.Session{}, err
	}
	events, err := c.history(ctx, value.ID)
	if err != nil {
		return wire.Session{}, err
	}
	out := wire.Session{SessionSummary: value.summary(bound), Permissions: []wire.PermissionRequest{}, Events: events}
	if link != nil {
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
func (c *connector) currentLocked(ctx context.Context, id string) (nativeSession, *agentLink, *attachedSession, error) {
	value, err := c.stored(ctx, id)
	if err != nil {
		return value, nil, nil, err
	}
	link, bound := c.liveLocked(value)
	value.compareWith(bound)
	return value, link, bound, nil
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
	link := c.links[agentTarget{value.AgentID, value.WorkspaceID}]
	if link == nil || value.Machine != c.machine || value.authority != link.program.authority {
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
		if link.conn == connection {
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

func (c *connector) create(ctx context.Context, link *agentLink, text string) (creation, error) {
	handle, _, err := link.conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: link.root.HostPath, MCPServers: []acp.MCPServer{}})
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
	value := newSession(c.machine, native, link)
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
