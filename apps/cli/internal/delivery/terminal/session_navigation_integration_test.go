package terminal

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/localstate"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestTerminalRetiresTheSourceWatchWhenTheForkOpens(t *testing.T) {
	const forkTitle = "Navigation target"
	connection, source := openSessionNavigationRuntime(t)
	gotRefresh := make(chan context.Context, 1)
	gotFork := make(chan context.Context, 1)
	releaseRefresh := make(chan struct{})
	releaseFork := make(chan struct{})
	backend := &heldNavigationReads{
		Connection: connection, source: source, forkTitle: forkTitle,
		refresh: heldSessionRead{captured: gotRefresh, release: releaseRefresh},
		fork:    heldSessionRead{captured: gotFork, release: releaseFork},
	}
	host := openSessionNavigationTerminal(t, backend, source)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	relocated := t.TempDir()
	updated, err := connection.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: source.ID, Workspace: &relocated, Version: source.Version,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.WorkspaceID == source.WorkspaceID {
		t.Fatal("Runtime kept the original workspace")
	}
	refreshCtx := awaitSessionRead(t, ctx, gotRefresh, "source refresh")
	if !host.Type("/fork "+forkTitle) || !host.Press(input.Enter) {
		t.Fatal("terminal refused the fork command")
	}
	forkCtx := awaitSessionRead(t, ctx, gotFork, "fork snapshot")
	select {
	case <-refreshCtx.Done():
		t.Fatal("the source watch ended before the fork opened")
	case <-forkCtx.Done():
		t.Fatal("the source watch canceled navigation to the committed fork")
	default:
	}
	close(releaseFork)
	host.Shows(t, "Flame  "+forkTitle)
	page, err := connection.ListSessions(ctx, conversation.SessionQuery{Search: forkTitle})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].WorkspaceID != source.WorkspaceID {
		t.Fatalf("fork lost the displayed workspace %s: %+v", source.WorkspaceID, page.Items)
	}
	select {
	case <-refreshCtx.Done():
		close(releaseRefresh)
	case <-ctx.Done():
		t.Fatal("the previous Session watch remained active after navigation")
	}
}

func TestTerminalCanOpenTheCommittedForkAfterOpeningStops(t *testing.T) {
	t.Run("snapshot_fails", func(t *testing.T) { verifyCommittedForkOpening(t, false) })
	t.Run("opening_canceled", func(t *testing.T) { verifyCommittedForkOpening(t, true) })
}

func verifyCommittedForkOpening(t *testing.T, cancelOpening bool) {
	t.Helper()
	const title = "Recovery target"
	connection, source := openSessionNavigationRuntime(t)
	captured := make(chan string, 1)
	release := make(chan struct{})
	backend := &unavailableForkSnapshot{Connection: connection, title: title, captured: captured, release: release}
	host := openSessionNavigationTerminal(t, backend, source)
	if !host.Type("/fork "+title) || !host.Press(input.Enter) {
		t.Fatal("terminal refused the fork command")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var committed string
	select {
	case committed = <-captured:
	case <-ctx.Done():
		t.Fatal("terminal did not read the committed fork", context.Cause(ctx))
	}
	acknowledgement := "forked the session · " + title
	host.Shows(t, acknowledgement+" · opening")
	if cancelOpening {
		if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
			t.Fatal("terminal refused to cancel opening the fork")
		}
		host.Shows(t, acknowledgement+" · not opened")
	} else {
		close(release)
		host.Shows(t, acknowledgement+" · could not open it")
	}
	if !host.Type("/sessions") || !host.Press(input.Enter) {
		t.Fatal("terminal refused to open Sessions")
	}
	host.Shows(t, "search sessions")
	openSessionByTitle(t, host, title, "No runs yet")
	host.Shows(t, "Flame  "+title)
	page, err := connection.ListSessions(ctx, conversation.SessionQuery{Search: title})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(page.Items))
	for _, found := range page.Items {
		ids = append(ids, found.ID)
	}
	if !slices.Equal(ids, []string{committed}) {
		t.Fatalf("committed fork %s has unexpected catalog entries %v", committed, ids)
	}
}

func TestTerminalRelocationKeepsTheSelectedRemoteDirectory(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	selected := filepath.Join(source.Workspace.Path, "review ")
	for _, dir := range []string{selected, filepath.Join(source.Workspace.Path, "review")} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	config := sessionNavigationConfig(connection, source)
	config.LocalDirectory.Path = t.TempDir()
	host, _, _ := runUIFromConfig(t, config)
	host.Shows(t, "Ask flame")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	changes, err := connection.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicSessions}}})
	if err != nil {
		t.Fatal(err)
	}
	invokeTerminalAction(t, host, "/relocate "+selected)
	for event, err := range changes {
		if err != nil {
			t.Fatal(err)
		}
		if event.Invalidate != nil && event.Invalidate.Ref != nil && *event.Invalidate.Ref == (protocol.Ref{Type: "Session", ID: source.ID}) {
			break
		}
	}
	snapshot, err := connection.GetSession(ctx, source.ID)
	if err != nil || snapshot.Workspace.Path != selected {
		t.Fatalf("relocated workspace = %q, %v, want %q", snapshot.Workspace.Path, err, selected)
	}
}

func TestPausedQueueNeedsAttentionOnlyWhileItsSessionIsIdle(t *testing.T) {
	provider := httptest.NewServer(runtimefixture.StreamReply(t, nil))
	t.Cleanup(provider.Close)
	var workspaceUnavailable atomic.Bool
	connection, session := terminalProxy(t, provider.URL, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		if workspaceUnavailable.Load() && req.Header.Get("X-Method") == "workspaces.list" {
			http.Error(w, "workspace lookup unavailable", http.StatusServiceUnavailable)
			return
		}
		next.ServeHTTP(w, req)
	})
	host, _, store := runUIFromConfig(t, sessionNavigationConfig(connection, session))
	host.Shows(t, "Ask flame")
	invokeTerminalAction(t, host, "first review")
	host.Shows(t, "Inspecting")
	invokeTerminalAction(t, host, "hold this follow-up")
	host.Shows(t, "1 queued")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	target := targetAfterStop(t, ctx, connection, session.ID, func() { pressTerminalStop(t, host) })
	host.Shows(t, "Canceled")
	// The generated title advances the version required by deletion.
	host.Shows(t, "Flame  "+runtimefixture.MaintenanceReply)
	invokeTerminalAction(t, host, "/new")
	host.Shows(t, "Quick actions")
	host.Shows(t, "1 session waiting")

	// A catalog change can report activity even when workspace details are unavailable.
	workspaceUnavailable.Store(true)
	opened, err := connection.StartRun(authoring.StartRun{
		Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "another client is working"}},
	}).Begin(ctx, connection.NewCommand())
	if err != nil {
		t.Fatal(err)
	}
	host.Hides(t, "1 session waiting")
	workspaceUnavailable.Store(false)
	view, err := connection.GetSession(ctx, session.ID)
	if err != nil || view.Info.ActiveRootID != opened.RunID {
		t.Fatalf("active Run = %q, want %q: %v", view.Info.ActiveRootID, opened.RunID, err)
	}
	if _, err := connection.CancelRun(ctx, view.CancelRequest(opened.RunID, "the other client stopped")); err != nil {
		t.Fatal(err)
	}
	host.Shows(t, "1 session waiting")
	if n := store().Queue().WaitingCount(session.ID); n != 1 {
		t.Fatalf("queued prompts after the other Run = %d", n)
	}
	current, err := connection.ReadSessionInfo(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := connection.DeleteSession(ctx, current.Deletion()); err != nil {
		t.Fatal(err)
	}
	host.Hides(t, "1 session waiting")
}

func TestSlowQueueStatusDoesNotHideAnotherSessionsQuestion(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeInteractiveModel))
	t.Cleanup(provider.Close)
	connection, source := openTerminalIntegrationRuntime(t, provider.URL)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	other, err := connection.CreateSession(ctx, source.Workspace.Path)
	if err != nil {
		t.Fatal(err)
	}
	const title = "Other review"
	if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{SessionID: other.ID, Version: other.Version, Title: new(title)}); err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	seedEditedPrompt(t, directory, source.ID, "pending reply")
	reads, release := make(chan context.Context, 1), make(chan struct{})
	backend := &heldAwayRead{Connection: connection, id: source.ID, read: heldSessionRead{captured: reads, release: release}}
	config := sessionNavigationConfig(backend, source)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, _, _ := runUIFromConfig(t, config)
	host.Shows(t, "1 queued")
	invokeTerminalAction(t, host, "/sessions")
	host.Shows(t, "search sessions")
	openSessionByTitle(t, host, title)
	host.Shows(t, "Flame  "+title)
	awaitSessionRead(t, ctx, reads, "the paused queue's session")
	invokeTerminalAction(t, host, "/new")
	host.Hides(t, "Flame  "+title)
	host.Shows(t, "Quick actions")
	target, err := connection.PrepareStart(ctx, authoring.Destination{SessionID: other.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.StartRun(authoring.StartRun{
		Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "exercise the question branch"}},
	}).Begin(ctx, connection.NewCommand()); err != nil {
		t.Fatal(err)
	}
	host.Shows(t, "1 session waiting")
	close(release)
	host.Shows(t, "2 sessions waiting")
}

type heldAwayRead struct {
	*runtimebinding.Connection
	id   string
	read heldSessionRead
}

func (h *heldAwayRead) ReadSessionCard(ctx context.Context, id string) (protocol.SessionCard, error) {
	session, err := h.Connection.ReadSessionCard(ctx, id)
	if id == h.id && err == nil {
		err = h.read.wait(ctx)
	}
	return session, err
}

func TestTerminalSessionEditsPreserveUnseenChangesFromAnotherClient(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	notifications := make(chan struct{})
	backend := &delayedSessionUpdates{Runtime: delayedSessionNotifications{connection, notifications}}
	allowRelocation := backend.hold()
	config := sessionNavigationConfig(backend, source)
	host, _, _ := runUIFromConfig(t, config)
	host.Shows(t, "Ask flame")

	otherWorkspace := t.TempDir()
	title := "Other client"
	if !host.Resize(len(otherWorkspace)+len(title)+48, 28) {
		t.Fatal("could not resize the terminal to show the workspace and title")
	}
	other, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{
		SessionID: source.ID, Workspace: &otherWorkspace, Version: source.Version,
	})
	if err != nil {
		t.Fatal(err)
	}
	relocated, err := connection.ReadSessionInfo(t.Context(), source.ID)
	if err != nil || !reflect.DeepEqual(relocated.Session, other) {
		t.Fatalf("relocated session = %+v, want %+v, err %v", relocated, other, err)
	}
	invokeTerminalAction(t, host, "/relocate "+t.TempDir())
	host.Shows(t, "could not relocate the session:")
	allowRelocation()
	host.Shows(t, otherWorkspace)
	host.Shows(t, "could not relocate the session:")
	stored, err := connection.GetSession(t.Context(), source.ID)
	if err != nil || !reflect.DeepEqual(stored.Session(), relocated) {
		t.Fatalf("stale relocation replaced the committed session: %+v, %v", stored.Session(), err)
	}
	invokeTerminalAction(t, host, "/model")
	host.Shows(t, "search models")
	if !host.Type("deepseek/deepseek-v4-pro") {
		t.Fatal("terminal refused to filter the model catalog")
	}
	host.Shows(t, "DeepSeek V4 Pro")
	allowDefaults := backend.hold()
	other, err = connection.UpdateSession(t.Context(), conversation.UpdateSession{
		SessionID: source.ID, Title: &title, Version: other.Version,
	})
	if err != nil {
		t.Fatal(err)
	}
	defaults, err := connection.SetSessionDefaults(t.Context(), protocol.SetSessionDefaultsRequest{
		SessionID: source.ID, Version: source.Defaults.Version, MaxModelCalls: protocol.Set(int64(7)),
	})
	if err != nil || defaults.MaxModelCalls != 7 {
		t.Fatalf("independent model defaults = %+v, %v", defaults, err)
	}
	committed, err := connection.GetSession(t.Context(), source.ID)
	if err != nil || committed.Info.Title != title || committed.Info.Version != other.Version || !reflect.DeepEqual(committed.Info.Defaults, defaults) {
		t.Fatalf("independent model defaults lost the new metadata: %+v, %v", committed.Session(), err)
	}
	if !host.Press(input.Enter) {
		t.Fatal("terminal refused the model selection")
	}
	host.Shows(t, "could not change the model:")
	allowDefaults()
	host.Shows(t, title)
	host.Shows(t, "could not change the model:")
	stored, err = connection.GetSession(t.Context(), source.ID)
	if err != nil || !reflect.DeepEqual(stored.Session(), committed.Session()) {
		t.Fatalf("stale terminal edits replaced the committed session: %+v, %v", stored.Session(), err)
	}

	title = "Before subscription"
	if _, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{
		SessionID: source.ID, Title: &title, Version: other.Version,
	}); err != nil {
		t.Fatal(err)
	}
	close(notifications)
	host.Shows(t, title)
	host.Shows(t, "could not change the model:")
}

type delayedSessionUpdates struct {
	Runtime
	blocked atomic.Pointer[chan struct{}]
}

func (s *delayedSessionUpdates) hold() func() {
	gate := make(chan struct{})
	s.blocked.Store(&gate)
	return func() { close(gate) }
}

func (s *delayedSessionUpdates) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	watch, err := s.Runtime.ObserveSession(ctx, id)
	if err != nil {
		return conversation.Observation{}, err
	}
	updates := watch.Updates
	watch.Updates = func(yield func(conversation.SessionEvent, error) bool) {
		for event, err := range updates {
			if gate := s.blocked.Load(); gate != nil {
				select {
				case <-*gate:
				case <-ctx.Done():
					return
				}
			}
			if !yield(event, err) {
				return
			}
		}
	}
	return watch, nil
}

type delayedSessionNotifications struct {
	*runtimebinding.Connection
	resume <-chan struct{}
}

func (s delayedSessionNotifications) Subscribe(ctx context.Context, subscription protocol.WatchRuntimeRequest) (iter.Seq2[protocol.CatalogEvent, error], error) {
	select {
	case <-s.resume:
		return s.Connection.Subscribe(ctx, subscription)
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

func openSessionNavigationRuntime(t *testing.T, executables ...string) (*runtimebinding.Connection, conversation.Session) {
	t.Helper()
	return openTerminalThrough(t, uncalledProvider(t), nil, executables...)
}

func uncalledProvider(t *testing.T) string {
	t.Helper()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the terminal called the model provider")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(provider.Close)
	return provider.URL
}

func openTerminalIntegrationRuntime(t *testing.T, providerURL string, executables ...string) (*runtimebinding.Connection, conversation.Session) {
	t.Helper()
	connection, session := openTerminalThrough(t, providerURL, nil, executables...)
	awaitProviderProgram(t, connection)
	return connection, session
}

// awaitProviderProgram keeps the time that the system takes to check a new
// program out of the turn under test.
func awaitProviderProgram(t *testing.T, connection *runtimebinding.Connection) {
	t.Helper()
	if _, err := connection.ListModels(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func openTerminalThrough(t *testing.T, providerURL string, route func(string) string, executables ...string) (*runtimebinding.Connection, conversation.Session) {
	t.Helper()
	workspace := t.TempDir()
	service := startTerminalService(t, workspace, providerURL, executables...)
	if route != nil {
		service.Endpoint = route(service.Endpoint)
	}
	return connectTerminal(t, service.RemoteConfig, workspace)
}

func startTerminalService(t *testing.T, workspace, providerURL string, executables ...string) runtimefixture.Service {
	t.Helper()
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", "deepseek-chat")
	t.Setenv("FLAME_APIKEY", "integration-key")
	t.Setenv("FLAME_BASEURL", providerURL)
	return runtimefixture.StartService(t, workspace, os.Environ(), executables...)
}

func connectTerminal(t *testing.T, remote runtimeclient.RemoteConfig, workspace string) (*runtimebinding.Connection, conversation.Session) {
	t.Helper()
	owner := runtimebinding.NewOwner(runtimebinding.Config{RemoteToken: remote.Token, OpenJournal: localstate.Root(t.TempDir()).OpenJournal})
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	connection, err := owner.Connection(t.Context(), settings.Runtime{Endpoint: remote.Endpoint})
	if err != nil {
		t.Fatal(err)
	}
	created, err := connection.CreateSession(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	source, err := connection.ReadSessionInfo(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	return connection, source
}

func openSessionByTitle(t *testing.T, host *uitest.Host, title string, preview ...string) {
	t.Helper()
	// The target can be selected before the search and its preview repaint.
	// Enter only activates a selection in the last fully presented frame.
	query := "a:" + title
	if !host.Type(query) {
		t.Fatal("terminal refused to search Sessions")
	}
	host.Shows(t, query)
	host.Shows(t, "❯ ○ "+title)
	for _, text := range preview {
		host.Shows(t, text)
	}
	if !host.Press(input.Enter) {
		t.Fatal("terminal refused to open the selected session")
	}
}

func openSessionNavigationTerminal(t *testing.T, backend Runtime, source conversation.Session) *uitest.Host {
	t.Helper()
	host, _, _ := runUIFromConfig(t, sessionNavigationConfig(backend, source))
	host.Shows(t, "Ask flame")
	return host
}

func sessionNavigationConfig(backend Runtime, source conversation.Session) Config {
	return Config{
		Runtime: backend, Workspace: source.Workspace.Path,
		SessionID: source.ID,
		Settings:  settings.Default(),
	}
}

type unavailableForkSnapshot struct {
	*runtimebinding.Connection
	title    string
	captured chan<- string
	release  <-chan struct{}
	injected atomic.Bool
}

func (s *unavailableForkSnapshot) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	observed, err := s.Connection.ObserveSession(ctx, id)
	if err == nil && observed.Snapshot.Info.Title == s.title && s.injected.CompareAndSwap(false, true) {
		s.captured <- id
		select {
		case <-s.release:
			return conversation.Observation{}, errors.New("snapshot unavailable")
		case <-ctx.Done():
			return conversation.Observation{}, context.Cause(ctx)
		}
	}
	return observed, err
}

type heldNavigationReads struct {
	*runtimebinding.Connection
	source    conversation.Session
	forkTitle string
	refresh   heldSessionRead
	fork      heldSessionRead
}

func (r *heldNavigationReads) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	observed, err := r.Connection.ObserveSession(ctx, id)
	if err != nil {
		return observed, err
	}
	switch {
	case id == r.source.ID:
		updates := observed.Updates
		observed.Updates = func(yield func(conversation.SessionEvent, error) bool) {
			for event, err := range updates {
				if event.Change != nil && r.refresh.wait(ctx) != nil {
					return
				}
				if !yield(event, err) {
					return
				}
			}
		}
	case observed.Snapshot.Info.Title == r.forkTitle:
		err = r.fork.wait(ctx)
	}
	return observed, err
}

type heldSessionRead struct {
	captured chan<- context.Context
	release  <-chan struct{}
}

func (r heldSessionRead) wait(ctx context.Context) error {
	select {
	case r.captured <- ctx:
	default:
	}
	select {
	case <-r.release:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func awaitSessionRead(t *testing.T, ctx context.Context, reads <-chan context.Context, label string) context.Context {
	t.Helper()
	select {
	case captured := <-reads:
		return captured
	case <-ctx.Done():
		t.Fatalf("terminal did not read %s: %v", label, context.Cause(ctx))
		return nil
	}
}
