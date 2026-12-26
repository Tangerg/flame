package runtimebinding

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestRemoteConnectionRecoversLostDeletionAcknowledgement(t *testing.T) {
	configureIntegrationRuntime(t)
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	target, err := url.Parse(remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	var deletes, lookups atomic.Int32
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
	proxy.ModifyResponse = func(response *http.Response) error {
		if response.Request.Header.Get("X-Method") == "commands.get" {
			lookups.Add(1)
		}
		if response.Request.Header.Get("X-Method") == "sessions.delete" && deletes.Add(1) == 1 {
			_ = response.Body.Close()
			panic(http.ErrAbortHandler)
		}
		return nil
	}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	remote.Endpoint = server.URL
	connection := connectTestRuntime(t, remote.RemoteConfig)
	created, err := connection.CreateSession(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := mutation.NewReplayPolicy(connection.Discovery().ServerCapabilities, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store := openTestWorkbench(t, t.TempDir())
	result, err := session.Delete(t.Context(), connection, store, created, policy)
	if err != nil || result.LocalCleanupError != nil {
		t.Fatalf("delete after lost reply = %+v, %v", result, err)
	}
	if deletes.Load() != 1 || lookups.Load() != 1 {
		t.Fatalf("lost response sent %d writes and %d lookups, want one of each", deletes.Load(), lookups.Load())
	}
	if _, ok := store.PendingSessionDeletion(created.ID); ok {
		t.Fatal("confirmed deletion is still in the workbench")
	}
	if _, err := connection.GetSession(t.Context(), created.ID); !errors.Is(err, conversation.ErrNotFound) {
		t.Fatalf("session after deletion = %v", err)
	}
}

func TestLostFeedbackAndUploadResumeTheirOriginalWritesAfterReopening(t *testing.T) {
	configureRecordingModel(t)
	ctx := t.Context()
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	target, err := url.Parse(remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	var offline atomic.Bool
	var votes, uploads atomic.Int32
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
	proxy.ModifyResponse = func(response *http.Response) error {
		request := response.Request
		method := request.Header.Get("X-Method")
		vote := method == "feedback.record"
		upload := request.Method == http.MethodPost && request.URL.Path == "/content"
		if vote {
			votes.Add(1)
		}
		if upload {
			uploads.Add(1)
		}
		if offline.Load() && (vote || upload || method == "commands.get") {
			_ = response.Body.Close()
			panic(http.ErrAbortHandler)
		}
		return nil
	}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	config := Config{RemoteToken: remote.Token, OpenWorkbench: workbenchdb.ForTargets(t.TempDir())}
	open := func() (*Owner, *Connection) {
		t.Helper()
		owner := NewOwner(config)
		connection, err := owner.Connection(ctx, settings.Runtime{Endpoint: server.URL})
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
		stream, err := connection.StartRun(ctx, testStartRequest(t, connection, created.ID, prompt))
		if err != nil {
			t.Fatal(err)
		}
		awaitRunBoundary(t, ctx, connection, created.ID, stream.RunID)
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
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	message := authoring.Message{Text: "Read this note", Attachments: []authoring.PlacedAttachment{{Attachment: authoring.Attachment{ID: "note", Kind: protocol.InputAttachment, Name: filepath.Base(path), Path: path, Size: int64(len(content)), MimeType: "text/plain"}}}}
	offline.Store(true)
	if _, err := connection.RecordLatestFeedback(ctx, created.Key(), source, []byte(`{"rating":"positive","text":"original"}`)); !errors.Is(err, authoring.ErrCommandOutcomeUnknown) {
		t.Fatalf("lost feedback acknowledgement = %v", err)
	}
	if _, err := connection.CaptureAttachments(ctx, message); !errors.Is(err, authoring.ErrCommandOutcomeUnknown) {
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
	store, err := connection.CommandStore()
	if err != nil {
		t.Fatal(err)
	}
	if pending, err := store.PendingWrites(); err != nil || len(pending) != 2 {
		t.Fatalf("pending after reopening = %+v, %v", pending, err)
	}
	if latest := run("Newer reply"); latest == original {
		t.Fatal("expected a new target")
	}
	id, err := connection.RecordLatestFeedback(ctx, created.Key(), source, []byte(`{"text":"original","rating":"positive"}`))
	if err != nil || id != original || votes.Load() != 1 {
		t.Fatalf("resumed feedback targeted %q, want %q in one submission, got %d submissions, %v", id, original, votes.Load(), err)
	}
	blocks, err := connection.CaptureAttachments(ctx, message)
	if err != nil || len(blocks) != 1 || blocks[0].Ref == "" || uploads.Load() != 1 {
		t.Fatalf("resumed attachments = %+v after %d uploads, %v", blocks, uploads.Load(), err)
	}
	if pending, err := store.PendingWrites(); err != nil || len(pending) != 0 {
		t.Fatalf("unsettled after recovery = %+v, %v", pending, err)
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
	target, err := url.Parse(remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	var offline atomic.Bool
	var sent atomic.Int32
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
	proxy.ModifyResponse = func(response *http.Response) error {
		method := response.Request.Header.Get("X-Method")
		if method == "runs.cancel" {
			sent.Add(1)
		}
		if offline.Load() && (method == "runs.cancel" || method == "commands.get") {
			_ = response.Body.Close()
			panic(http.ErrAbortHandler)
		}
		return nil
	}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	remote.Endpoint = server.URL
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
	started, err := connection.StartRun(ctx, testStartRequest(t, connection, session.ID, runtimefixture.DelegateApprovalProbe))
	if err != nil {
		t.Fatal(err)
	}
	if len(awaitRunBoundary(t, ctx, connection, session.ID, started.RunID).Interrupts) == 0 {
		t.Fatal("the Run did not reach the delegated approval")
	}
	watch, err := connection.ObserveSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	cancel := conversation.CancelRun{SessionKey: session.Key(), RunID: started.RunID, Reason: "stop this approval"}
	offline.Store(true)
	if _, err := connection.CancelRun(ctx, cancel); !errors.Is(err, authoring.ErrCommandOutcomeUnknown) {
		t.Fatalf("lost cancellation reply = %v", err)
	}
	store, err := connection.CommandStore()
	if err != nil {
		t.Fatal(err)
	}
	pending, err := store.PendingWrites()
	if err != nil || len(pending) != 1 || pending[0].Method != "runs.cancel" {
		t.Fatalf("pending cancellation = %+v, %v", pending, err)
	}
	finished := false
	for update, err := range watch.Updates {
		if err != nil {
			t.Fatal(err)
		}
		if update.Snapshot != nil {
			if run, found := update.Snapshot.RunByID(started.RunID); found && run.Status == protocol.RunStatusFinished {
				finished = true
				break
			}
		}
	}
	if !finished {
		t.Fatal("the canceled Run did not finish")
	}
	offline.Store(false)
	recovered, err := connection.CancelRun(ctx, cancel)
	if err != nil || recovered.RunID != started.RunID || sent.Load() != 1 {
		t.Fatalf("original decision = %+v after %d dispatches, %v", recovered, sent.Load(), err)
	}
	again, err := connection.CancelRun(ctx, cancel)
	if err != nil || again.State != protocol.CancellationAlreadyEnded || again.Outcome == nil || again.Outcome.Kind != runoutcome.Canceled {
		t.Fatalf("new cancellation after settlement = %+v, %v", again, err)
	}
	if pending, err := store.PendingWrites(); err != nil || len(pending) != 0 || sent.Load() != 1 {
		t.Fatalf("cancellation left pending = %+v, dispatches %d, %v", pending, sent.Load(), err)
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
			result = protocol.NewPageWithCursor([]protocol.Item{}, cursor)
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
	_, err = connection.ReadSessionRuns(t.Context(), created.ID)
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
