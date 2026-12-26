package terminal

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/uitest"
)

func terminalWithFault(t *testing.T, intercept func(http.Handler, http.ResponseWriter, *http.Request)) (*runtimebinding.Connection, conversation.Session) {
	t.Helper()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("terminal observation called the model provider")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(provider.Close)
	return terminalProxy(t, provider.URL, intercept)
}

func terminalProxy(t *testing.T, provider string, intercept func(http.Handler, http.ResponseWriter, *http.Request)) (*runtimebinding.Connection, conversation.Session) {
	t.Helper()
	connection, session := openTerminalThrough(t, provider, func(endpoint string) string {
		target, err := url.Parse(endpoint)
		if err != nil {
			t.Fatal(err)
		}
		proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target) }}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			intercept(proxy, w, req)
		}))
		t.Cleanup(server.Close)
		return server.URL
	})
	awaitProviderProgram(t, connection)
	return connection, session
}

// loseReply lets the Runtime carry out a request whose reply never arrives.
func loseReply(t *testing.T, next http.Handler, request *http.Request) {
	reply := httptest.NewRecorder()
	next.ServeHTTP(reply, request)
	if reply.Code != http.StatusOK {
		t.Errorf("%s was refused at transport: %d", request.Header.Get("X-Method"), reply.Code)
	}
	panic(http.ErrAbortHandler)
}

type missingChange struct {
	http.ResponseWriter
	buffer []byte
	resume chan struct{}
}

func (w *missingChange) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *missingChange) Write(data []byte) (int, error) {
	w.buffer = append(w.buffer, data...)
	for {
		frame, rest, complete := bytes.Cut(w.buffer, []byte("\n\n"))
		if !complete {
			return len(data), nil
		}
		if w.resume != nil && bytes.Contains(frame, []byte(`"session.change"`)) {
			close(w.resume)
			w.resume = nil
		} else if _, err := w.ResponseWriter.Write(w.buffer[:len(frame)+2]); err != nil {
			return 0, err
		}
		w.buffer = rest
	}
}

func TestTerminalRecoversSessionGapWithoutRestartingTheRun(t *testing.T) {
	resume := make(chan struct{})
	provider := httptest.NewServer(runtimefixture.StreamReply(t, resume))
	t.Cleanup(provider.Close)
	var starts, watches atomic.Int32
	connection, session := terminalProxy(t, provider.URL, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		switch req.Header.Get("X-Method") {
		case "runs.start":
			starts.Add(1)
		case "sessions.watch":
			if watches.Add(1) == 1 {
				w = &missingChange{ResponseWriter: w, resume: resume}
			}
		}
		next.ServeHTTP(w, req)
	})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	target, err := connection.PrepareStart(ctx, authoring.Destination{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	started, err := connection.StartRun(authoring.StartRun{
		Target: target, Options: authoring.RunOptions{Provider: "deepseek", Model: "deepseek-chat"},
		Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Observe a missing batch."}},
	}).Begin(ctx, connection.NewCommand())
	if err != nil {
		t.Fatal(err)
	}
	changed := false
	follow := runworkflow.Follow{Source: connection, SessionID: session.ID, RootRunID: started.RootRunID, Update: func(update conversation.SessionUpdate) error {
		if !changed && update.Snapshot != nil {
			changed = true
			_, err := connection.SetFavorite(ctx, session.ID, update.Snapshot.Session.PreferencesVersion, true)
			return err
		}
		return nil
	}}
	final, err := follow.UntilBoundary(ctx)
	if err != nil || !final.Session.Favorite || len(final.Runs) != 1 || final.Session.LastRootOutcome != runoutcome.Completed ||
		!final.Session.Start.Allowed() || starts.Load() != 1 || watches.Load() != 2 {
		t.Fatalf("recovered session = %+v, starts=%d watches=%d: %v", final.Session, starts.Load(), watches.Load(), err)
	}
}

func TestTerminalOriginalPluginCommandCannotCompleteAnotherForm(t *testing.T) {
	var offline atomic.Bool
	var writes atomic.Int32
	connection, source := terminalWithFault(t, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		method := req.Header.Get("X-Method")
		if method == "plugins.call" {
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Error(err)
				return
			}
			req.Body.Close()
			req.Body = io.NopCloser(bytes.NewReader(body))
			if bytes.Contains(body, []byte("flame.schedules/create.v2")) {
				writes.Add(1)
				if offline.Load() {
					loseReply(t, next, req)
				}
			}
		}
		if offline.Load() && method == "commands.get" {
			loseReply(t, next, req)
		}
		next.ServeHTTP(w, req)
	})
	schedules := terminalActionInstallation(t, connection, "flame.schedules")
	view := schedules.Release.TerminalViews[0]
	action := view.Actions[slices.IndexFunc(view.Actions, func(a protocol.PluginTerminalAction) bool { return a.ID == "create" })]
	create := func(host *uitest.Host, title string) {
		t.Helper()
		host.Type("/schedules")
		host.Shows(t, view.Title)
		invokeTerminalAction(t, host, " create")
		host.Shows(t, "Create schedule")
		first := true
		for _, item := range action.Input {
			if item.Value.Form == nil {
				continue
			}
			if !first && !host.Press(input.Tab) {
				t.Fatal("could not focus the next schedule field")
			}
			first = false
			switch item.Path {
			case "/instructions", "/title":
				if !host.Type(title) {
					t.Fatal("could not enter schedule text")
				}
			}
		}
		host.Press(input.Enter)
	}
	directory := t.TempDir()
	cfg := sessionNavigationConfig(connection, source)
	cfg.OpenWorkbench = persistentTestWorkbench(directory)
	first, closeFirst, _ := runUIFromConfig(t, cfg)
	first.Shows(t, "Ask flame")
	offline.Store(true)
	create(first, "first schedule")
	first.Shows(t, "Create schedule is not confirmed")
	unconfirmed := func() []journal.Entry {
		t.Helper()
		pending, err := unconfirmedPluginCalls(connection)
		if err != nil {
			t.Fatal(err)
		}
		return pending
	}
	pending := unconfirmed()
	if len(pending) != 1 {
		t.Fatalf("got %d unresolved commands, want one", len(pending))
	}
	closeFirst()

	other, err := connection.CreateSession(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg = sessionNavigationConfig(connection, other)
	cfg.OpenWorkbench = persistentTestWorkbench(directory)
	second, _, _ := runUIFromConfig(t, cfg)
	second.Shows(t, "Ask flame")
	invokeTerminalAction(t, second, "/schedules create")
	second.Shows(t, "Create schedule is not confirmed")
	if writes.Load() != 1 || !reflect.DeepEqual(unconfirmed(), pending) {
		t.Fatal("a new form consumed the pending command")
	}
	target := protocol.ReleaseID{InstallationID: schedules.ID, Release: schedules.Selected.Digest}
	toggle := func(version string, enabled bool) string {
		t.Helper()
		result, err := connection.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{ReleaseID: target, Version: version, Enabled: enabled})
		if err != nil {
			t.Fatal(err)
		}
		return result.Version
	}
	offline.Store(false)
	disabled := toggle(schedules.Version, false)
	invokeTerminalAction(t, second, checkPluginCall(pending[0].ID))
	second.Shows(t, "confirmed the plugin command")
	if writes.Load() != 1 || len(unconfirmed()) != 0 {
		t.Fatal("receipt inspection dispatched a new write or left the original pending")
	}
	toggle(disabled, true)
	create(second, "second schedule")
	second.Shows(t, "create schedule done")
	if writes.Load() != 2 {
		t.Fatalf("saw %d schedule writes, want exactly two", writes.Load())
	}
	list := pending[0].Plugin.Binding
	list.Operation = view.List.Method
	result, err := connection.QueryPlugin(t.Context(), protocol.CallPluginRequest{InvocationTarget: list, Input: []byte(`{"limit":10}`)})
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Rows []struct {
			Title string `json:"title"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(result.Output, &page); err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, row := range page.Rows {
		titles = append(titles, row.Title)
	}
	slices.Sort(titles)
	if !slices.Equal(titles, []string{"first schedule", "second schedule"}) {
		t.Fatalf("installed schedule owner recorded %v", titles)
	}
}

func TestTerminalIsolatesAnUnreadableReleaseDuringStartupAndRefresh(t *testing.T) {
	var broken atomic.Pointer[protocol.ReleaseID]
	connection, source := terminalWithFault(t, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		if id := broken.Load(); id != nil && req.Header.Get("X-Method") == "plugins.release" {
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Error(err)
				return
			}
			req.Body.Close()
			if bytes.Contains(body, []byte(id.InstallationID)) {
				body = bytes.Replace(body, []byte(id.Release), []byte(strings.Repeat("0", len(id.Release))), 1)
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
		}
		next.ServeHTTP(w, req)
	})
	feedback := terminalActionInstallation(t, connection, "flame.feedback")
	trajectory := terminalActionInstallation(t, connection, "flame.trajectory")
	id := func(p protocol.PluginInstallation) *protocol.ReleaseID {
		return &protocol.ReleaseID{InstallationID: p.ID, Release: p.Selected.Digest}
	}
	broken.Store(id(feedback.PluginInstallation))
	host := openSessionNavigationTerminal(t, connection, source)
	invokeTerminalAction(t, host, "/feedback")
	host.Shows(t, "unknown command: /feedback")
	for range "/feedback" {
		host.Press(input.Backspace)
	}
	host.Type("/import")
	host.Shows(t, "Import and open a portable JSON session")
	broken.Store(id(trajectory.PluginInstallation))
	_, err := connection.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{
		ReleaseID: *id(feedback.PluginInstallation), Version: feedback.Version, Enabled: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	host.Shows(t, "plugin flame.trajectory release")
	host.Hides(t, "Import and open a portable JSON session")
	host.Press(input.Enter)
	host.Shows(t, "unknown command: /import")
	for range "/import" {
		host.Press(input.Backspace)
	}
	invokeTerminalAction(t, host, "/schedules")
	host.Shows(t, "Scheduled runs")
}

func TestTerminalGitFailuresCannotEndRuntimeObservation(t *testing.T) {
	var observeNext atomic.Bool
	refused := make(chan struct{})
	connection, source := terminalWithFault(t, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Method") == "changes.list" {
			if observeNext.CompareAndSwap(true, false) {
				defer close(refused)
			}
			// Drive a real Runtime refusal on the initial read and again after a file event.
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Error(err)
				return
			}
			req.Body.Close()
			body = bytes.Replace(body, []byte("workspaceId"), []byte("workspaceIx"), 1)
			req.Body = io.NopCloser(bytes.NewReader(body))
		}
		next.ServeHTTP(w, req)
	})
	host := openSessionNavigationTerminal(t, connection, source)
	host.Shows(t, "could not read the workspace changes")
	rename := func(title string) {
		t.Helper()
		next, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{SessionID: source.ID, Version: source.Version, Title: &title})
		if err != nil {
			t.Fatal(err)
		}
		source = next
		host.Shows(t, title)
	}
	rename("After cold failure")
	observeNext.Store(true)
	if err := os.WriteFile(filepath.Join(source.Workspace.Path, "observed.txt"), []byte("hot"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-refused:
	case <-time.After(10 * time.Second):
		t.Fatal("workspace changes were no longer observed after the first failed read")
	}
	host.Shows(t, "could not read the workspace changes")
	rename("After hot failure")
}
