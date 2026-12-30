package runtimebinding

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/localstate"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestSessionReceiptsSurviveUnavailableSessionAndWorkspaceReads(t *testing.T) {
	configureIntegrationRuntime(t)
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	observer := connectTestRuntime(t, remote.RemoteConfig)
	var reads atomic.Int32
	remote.Endpoint = loseReplies(t, remote.Endpoint, func(request *http.Request) bool {
		switch request.Header.Get("X-Method") {
		case "sessions.get", "sessions.snapshot", "workspaces.list":
			reads.Add(1)
			return true
		}
		return false
	})
	writer := connectTestRuntime(t, remote.RemoteConfig)
	ctx := t.Context()
	created, err := writer.CreateSession(ctx, workspace)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := writer.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: created.ID, Version: created.Version, Title: new("Reviewed"),
	})
	if err != nil || updated.ID != created.ID || updated.Version == created.Version || updated.Title != "Reviewed" {
		t.Fatalf("rename receipt = %+v, %v", updated, err)
	}
	fork, err := writer.ForkFromSession(ctx, updated, "", "Review copy")
	if err != nil || fork.ID == updated.ID || fork.Title != "Review copy" {
		t.Fatalf("fork receipt = %+v, %v", fork, err)
	}
	archive, err := observer.ExportSession(ctx, protocol.ExportHistoryRequest{SessionKey: fork.Key(), Format: protocol.ExportArchive})
	if err != nil {
		t.Fatal(err)
	}
	choices, err := observer.PreviewImport(ctx, archive, fork.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := writer.ImportSession(ctx, choices.Current)
	if err != nil || restored.ID != fork.ID || restored.HistoryID == fork.HistoryID {
		t.Fatalf("restore receipt = %+v, %v", restored, err)
	}
	if reads.Load() != 0 {
		t.Fatalf("session writes requested %d session or workspace reads", reads.Load())
	}
	current, err := observer.ReadSessionInfo(ctx, fork.ID)
	if err != nil || current.Session != restored {
		t.Fatalf("restored session = %+v, want %+v, err %v", current, restored, err)
	}
}

func TestRemoteConnectionRecoversLostDeletionAcknowledgement(t *testing.T) {
	configureIntegrationRuntime(t)
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	var deletes, lookups atomic.Int32
	remote.Endpoint = loseReplies(t, remote.Endpoint, func(request *http.Request) bool {
		switch request.Header.Get("X-Method") {
		case "commands.get":
			lookups.Add(1)
		case "sessions.delete":
			return deletes.Add(1) == 1
		}
		return false
	})
	connection := connectTestRuntime(t, remote.RemoteConfig)
	created, err := connection.CreateSession(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	current, err := connection.ReadSessionInfo(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := connection.DeleteSession(t.Context(), current.Deletion()); err != nil {
		t.Fatalf("delete after a lost reply: %v", err)
	}
	if deletes.Load() != 1 || lookups.Load() != 1 {
		t.Fatalf("lost response sent %d writes and %d lookups, want one of each", deletes.Load(), lookups.Load())
	}
	if pending := pendingCommands(t, connection); len(pending) != 0 {
		t.Fatalf("confirmed deletion is still pending: %+v", pending)
	}
	if _, err := connection.GetSession(t.Context(), created.ID); !errors.Is(err, conversation.ErrNotFound) {
		t.Fatalf("session after deletion = %v", err)
	}
}

func TestLaterCredentialsAreStoredAfterOneWithoutAnAnswer(t *testing.T) {
	configureIntegrationRuntime(t)
	var presented atomic.Pointer[string]
	models := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presented.Store(new(r.Header.Get("Authorization")))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"listed-model","object":"model"}]}`)
	}))
	t.Cleanup(models.Close)
	for _, tt := range []struct {
		name    string
		arrives bool
	}{{"which_was_stored", true}, {"which_never_arrived", false}} {
		t.Run(tt.name, func(t *testing.T) {
			remote := runtimefixture.StartService(t, t.TempDir(), os.Environ())
			var offline atomic.Bool
			remote.Endpoint = breakConnection(t, remote.Endpoint, func(request *http.Request) breakage {
				switch {
				case !offline.Load():
					return intact
				case tt.arrives && request.Header.Get("X-Method") == "providers.update":
					return replyLost
				default:
					return requestLost
				}
			})
			connection := connectTestRuntime(t, remote.RemoteConfig)
			read := func() protocol.Provider {
				t.Helper()
				available, err := connection.ListModels(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				provider, known := available.Provider("openai-compatible")
				if !known {
					t.Fatal("the catalog leaves out the provider")
				}
				return provider
			}
			save := func(provider protocol.Provider, key string) error {
				_, err := connection.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{
					Provider: provider.ID, Version: provider.Version, BaseURL: protocol.Set(models.URL + "/v1"),
					Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new(key)},
				})
				return err
			}
			provider := read()
			offline.Store(true)
			if err := save(provider, "first-key"); !errors.Is(err, mutation.ErrOutcomeUnknown) {
				t.Fatalf("credential without an answer = %v", err)
			}
			offline.Store(false)
			provider = read()
			if provider.Credential.Configured != tt.arrives {
				t.Fatalf("first credential stored = %v", provider.Credential.Configured)
			}
			for _, key := range []string{"second-key", "first-key"} {
				if err := save(provider, key); err != nil {
					t.Fatal(err)
				}
				provider = read()
				if used := presented.Load(); used == nil || *used != "Bearer "+key {
					t.Fatalf("the provider was not asked with %s", key)
				}
			}
			if pending := pendingCommands(t, connection); len(pending) != 0 {
				t.Fatalf("settled changes are still pending: %+v", pending)
			}
		})
	}
}

func pendingCommands(t *testing.T, connection *Connection) []journal.Entry {
	t.Helper()
	commands, err := connection.Journal()
	if err != nil {
		t.Fatal(err)
	}
	pending, err := commands.Pending()
	if err != nil {
		t.Fatal(err)
	}
	return pending
}

func TestLostFeedbackAndUploadResumeTheirOriginalWritesAfterReopening(t *testing.T) {
	configureRecordingModel(t)
	ctx := t.Context()
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	var offline atomic.Bool
	var votes, uploads atomic.Int32
	endpoint := loseReplies(t, remote.Endpoint, func(request *http.Request) bool {
		method := request.Header.Get("X-Method")
		vote := method == "feedback.record"
		upload := request.Method == http.MethodPost && request.URL.Path == "/content"
		if vote {
			votes.Add(1)
		}
		if upload {
			uploads.Add(1)
		}
		return offline.Load() && (vote || upload || method == "commands.get")
	})
	config := Config{RemoteToken: remote.Token, OpenJournal: localstate.Root(t.TempDir()).OpenJournal}
	open := func() (*Owner, *Connection) {
		t.Helper()
		owner := NewOwner(config)
		connection, err := owner.Connection(ctx, settings.Runtime{Endpoint: endpoint})
		if err != nil {
			t.Fatal(err)
		}
		return owner, connection
	}
	owner, connection := open()
	created, err := connection.CreateSession(ctx, workspace)
	if err != nil {
		t.Fatal(err)
	}
	run := func(prompt string) string {
		t.Helper()
		awaitRunBoundary(t, ctx, connection, startTestRun(t, ctx, connection, testStartRequest(t, connection, created.ID, prompt)))
		for reply, err := range connection.RecentAssistantReplies(ctx, created.Key()) {
			if err != nil {
				t.Fatal(err)
			}
			if reply.EvidenceDigest == "" {
				t.Fatal("the reply has no settled evidence")
			}
			return reply.ID
		}
		t.Fatal("the model did not reply")
		return ""
	}
	original := run("First reply")
	roles, err := connection.client.ListRoles(ctx, protocol.ListRolesRequest{Role: "flame.feedback.v2"})
	if err != nil || len(roles.Data) != 1 || roles.Data[0].Resolved == nil {
		t.Fatalf("feedback source: %+v, %v", roles, err)
	}
	source := *roles.Data[0].Resolved
	path := filepath.Join(workspace, "note.txt")
	const content = "Attached to the original submission"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	message := authoring.Message{Text: "Read this note", Attachments: []authoring.PlacedAttachment{{Attachment: authoring.Attachment{ID: "note", Kind: protocol.InputAttachment, Name: filepath.Base(path), Path: path, Size: int64(len(content)), MIMEType: "text/plain"}}}}
	offline.Store(true)
	if _, err := connection.RecordLatestFeedback(ctx, created.Key(), source, []byte(`{"rating":"positive","text":"original"}`)); !errors.Is(err, mutation.ErrOutcomeUnknown) {
		t.Fatalf("lost feedback acknowledgement = %v", err)
	}
	if _, err := connection.CaptureAttachments(ctx, message, retry.Once); !errors.Is(err, mutation.ErrOutcomeUnknown) {
		t.Fatalf("lost upload acknowledgement = %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	offline.Store(false)
	owner, connection = open()
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	if pending := pendingCommands(t, connection); len(pending) != 2 {
		t.Fatalf("pending after reopening = %+v", pending)
	}
	if latest := run("Newer reply"); latest == original {
		t.Fatalf("target of the newer reply = %+v, want a new one", latest)
	}
	id, err := connection.RecordLatestFeedback(ctx, created.Key(), source, []byte(`{"text":"original","rating":"positive"}`))
	if err != nil || id != original || votes.Load() != 1 {
		t.Fatalf("resumed feedback targeted %q, want %q in one submission, got %d submissions, %v", id, original, votes.Load(), err)
	}
	blocks, err := connection.CaptureAttachments(ctx, message, retry.Once)
	if err != nil || len(blocks) != 1 || blocks[0].Ref == "" || uploads.Load() != 1 {
		t.Fatalf("resumed attachments = %+v after %d uploads, %v", blocks, uploads.Load(), err)
	}
	if pending := pendingCommands(t, connection); len(pending) != 0 {
		t.Fatalf("unsettled after recovery = %+v", pending)
	}
}

func TestLostCancellationReadsTheOriginalDecisionAfterRunFinishes(t *testing.T) {
	configureIntegrationRuntime(t)
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeDelegatedApproval))
	t.Cleanup(provider.Close)
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", "deepseek-chat")
	t.Setenv("FLAME_BASEURL", provider.URL)
	ctx := t.Context()
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	var offline atomic.Bool
	var sent atomic.Int32
	remote.Endpoint = loseReplies(t, remote.Endpoint, func(request *http.Request) bool {
		method := request.Header.Get("X-Method")
		if method == "runs.cancel" {
			sent.Add(1)
		}
		return offline.Load() && (method == "runs.cancel" || method == "commands.get")
	})
	connection := connectTestRuntime(t, remote.RemoteConfig)
	policy, err := connection.GetApprovalMode(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe, Version: policy.Version}); err != nil {
		t.Fatal(err)
	}
	session, err := connection.CreateSession(ctx, workspace)
	if err != nil {
		t.Fatal(err)
	}
	admitted := startTestRun(t, ctx, connection, testStartRequest(t, connection, session.ID, runtimefixture.DelegateApprovalProbe))
	runID := admitted.RunID
	if len(awaitRunBoundary(t, ctx, connection, admitted).Interrupts) == 0 {
		t.Fatal("the Run did not reach the delegated approval")
	}
	watch, err := connection.ObserveSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	cancel := watch.Snapshot.CancelRequest(runID, "stop this approval")
	offline.Store(true)
	if _, err := connection.CancelRun(ctx, cancel); !errors.Is(err, mutation.ErrOutcomeUnknown) {
		t.Fatalf("lost cancellation reply = %v", err)
	}
	if pending := pendingCommands(t, connection); len(pending) != 1 || pending[0].Method != "runs.cancel" {
		t.Fatalf("pending cancellation = %+v", pending)
	}
	finished := false
	view := watch.Snapshot
	for update, err := range watch.Updates {
		if err != nil {
			t.Fatal(err)
		}
		if update.Change != nil {
			view, err = update.Change(view)
			if err != nil {
				t.Fatal(err)
			}
			if run, found := view.RunByID(runID); found && run.Status == protocol.RunStatusFinished {
				finished = true
				break
			}
		}
	}
	if !finished {
		t.Fatal("the canceled Run did not finish")
	}
	offline.Store(false)
	// The next client knows the Run ID but no longer has its active view.
	cancel.Condition = ""
	recovered, err := connection.CancelRun(ctx, cancel)
	if err != nil || recovered.RunID != runID || sent.Load() != 1 {
		t.Fatalf("original decision = %+v after %d dispatches, %v", recovered, sent.Load(), err)
	}
	again, err := connection.CancelRun(ctx, cancel)
	if err != nil || again.State != protocol.CancellationAlreadyEnded || again.Outcome == nil || again.Outcome.Kind != runoutcome.Canceled {
		t.Fatalf("new cancellation after settlement = %+v, %v", again, err)
	}
	if pending := pendingCommands(t, connection); len(pending) != 0 || sent.Load() != 1 {
		t.Fatalf("cancellation left pending = %+v, dispatches %d", pending, sent.Load())
	}
}

func TestRemoteHistoryRejectsRepeatedContinuation(t *testing.T) {
	configureIntegrationRuntime(t)
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	target, err := url.Parse(remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.Header.Get("X-Method")
		if method != "runs.list" && method != "items.list" {
			proxy.ServeHTTP(w, r)
			return
		}
		var call struct {
			ID jsontext.Value `json:"id"`
		}
		if err := json.UnmarshalRead(r.Body, &call); err != nil {
			t.Error(err)
			return
		}
		var cursor string
		switch requests.Add(1) {
		case 1, 3:
			cursor = "page-A"
		case 2:
			cursor = "page-B"
		}
		var result any = protocol.NewPageWithCursor([]protocol.Run{}, cursor)
		if method == "items.list" {
			result = protocol.ItemPage{
				Page: *protocol.NewPageWithCursor([]protocol.Item{}, cursor), Runs: []protocol.Run{}, Inputs: []protocol.InputRecord{},
			}
		}
		w.Header().Set("Flame-Revision", protocol.Version)
		w.Header().Set("Flame-Scope", r.Header.Get("Flame-Scope"))
		w.Header().Set("Content-Type", "application/json")
		if err := json.MarshalWrite(w, struct {
			Version string         `json:"jsonrpc"`
			ID      jsontext.Value `json:"id"`
			Result  any            `json:"result"`
		}{"2.0", call.ID, result}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	remote.Endpoint = server.URL
	connection := connectTestRuntime(t, remote.RemoteConfig)
	created, err := connection.CreateSession(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = connection.ReadSessionRuns(t.Context(), created.Key())
	if !errors.Is(err, conversation.ErrIncompatibleRuntime) || requests.Load() != 3 {
		t.Errorf("run history after %d pages: %v", requests.Load(), err)
	}
	requests.Store(0)
	var readErr error
	for _, err := range connection.RecentAssistantReplies(t.Context(), created.Key()) {
		readErr = err
	}
	if !errors.Is(readErr, conversation.ErrIncompatibleRuntime) || requests.Load() != 3 {
		t.Errorf("item history after %d pages: %v", requests.Load(), readErr)
	}
}
