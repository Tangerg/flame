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
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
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
	t.Helper()
	reply := httptest.NewRecorder()
	next.ServeHTTP(reply, request)
	if reply.Code != http.StatusOK {
		t.Errorf("%s was refused at transport: %d", request.Header.Get("X-Method"), reply.Code)
	}
	panic(http.ErrAbortHandler)
}

func TestFailedWatchLeavesAnUploadingPromptAvailableToTakeBack(t *testing.T) {
	watch, disconnect := context.WithCancel(t.Context())
	defer disconnect()
	upload := make(chan struct{})
	connection, source := terminalWithFault(t, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Header.Get("X-Method") == "sessions.watch":
			if watch.Err() != nil {
				http.Error(w, "session observation denied", http.StatusUnauthorized)
				return
			}
			ctx, cancel := context.WithCancel(req.Context())
			defer cancel()
			stop := context.AfterFunc(watch, cancel)
			defer stop()
			next.ServeHTTP(w, req.WithContext(ctx))
		case req.Method == http.MethodPost && req.URL.Path == "/content":
			_, _ = io.Copy(io.Discard, req.Body)
			close(upload)
			<-req.Context().Done()
		default:
			next.ServeHTTP(w, req)
		}
	})
	host := openSessionNavigationTerminal(t, connection, source)
	brief := filepath.Join(t.TempDir(), "brief.txt")
	if err := os.WriteFile(brief, []byte("draft"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !host.Type("/attach "+brief) || !host.Press(input.Enter) {
		t.Fatal("terminal refused an attachment")
	}
	host.Shows(t, "attached brief.txt")
	if !host.Type("review this") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the first prompt")
	}
	select {
	case <-upload:
	case <-time.After(20 * time.Second):
		t.Fatal("the upload did not begin")
	}
	disconnect()
	host.Shows(t, "transport returned http 401")
	if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
		t.Fatal("terminal refused to cancel the upload")
	}
	host.Shows(t, "❯ @brief.txt review this")
	host.Shows(t, "enter send")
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
	info, err := connection.ReadSessionInfo(t.Context(), other.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg = sessionNavigationConfig(connection, info)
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
	version := source.Version
	rename := func(title string) {
		t.Helper()
		next, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{SessionID: source.ID, Version: version, Title: &title})
		if err != nil {
			t.Fatal(err)
		}
		version = next.Version
		host.Shows(t, title)
	}
	rename("After cold failure")
	observeNext.Store(true)
	if err := os.WriteFile(filepath.Join(source.Workspace.Path, "observed.txt"), []byte("hot"), 0o600); err != nil {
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
