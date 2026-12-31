package runtime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

func TestRuntimeClients(t *testing.T) {
	rt := openTestRuntime(t, isolatedConfig(t))
	discovery, err := rt.Discover(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := rt.endpoint(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	host, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: endpoint, PluginControl: http.NotFoundHandler(), Addr: "127.0.0.1:0",
		LocalToken: "test-local-token",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(host.Handler())
	t.Cleanup(server.Close)

	t.Run("public_build_agrees_with_discovery", func(t *testing.T) {
		res, err := server.Client().Get(server.URL + protocol.InfoPath)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var info protocol.RuntimeInfo
		if err := json.UnmarshalRead(res.Body, &info); err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK || info.Build == "" || info.Build != discovery.ServerInfo.Build || info.Revision != discovery.Revision {
			t.Fatalf("public Runtime info %+v disagrees with discovery %+v, revision %s", info, discovery.ServerInfo, discovery.Revision)
		}
	})

	t.Run("only_a_matching_public_build_establishes_the_scope", func(t *testing.T) {
		var reads atomic.Int32
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != protocol.InfoPath || reads.Add(1) == 2 {
				host.Handler().ServeHTTP(w, r)
				return
			}
			captured := httptest.NewRecorder()
			host.Handler().ServeHTTP(captured, r)
			var info protocol.RuntimeInfo
			if err := json.Unmarshal(captured.Body.Bytes(), &info); err != nil {
				t.Error(err)
				http.Error(w, "invalid info", http.StatusInternalServerError)
				return
			}
			info.Build += "-replaced"
			w.Header().Set("Content-Type", protocol.RPCDocumentMediaType)
			if err := json.MarshalWrite(w, info); err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(proxy.Close)
		client := remoteTestClient(t, proxy.URL)
		reject := func() {
			t.Helper()
			if value, err := client.Discover(t.Context()); value != nil || !errors.Is(err, protocol.ErrInvalidResponse) {
				t.Fatalf("discovery from a different build: %+v, %v", value, err)
			}
		}
		reject()
		if _, err := client.ListSessions(t.Context(), protocol.ListSessionsRequest{}); err != nil {
			t.Fatal(err)
		}
		if got := reads.Load(); got != 2 {
			t.Fatalf("public reads after rejected discovery = %d, want 2", got)
		}
		reject()
	})

	t.Run("respond_acknowledgement_must_match_the_requested_input", func(t *testing.T) {
		testResponseAcknowledgements(t, host.Handler(), discovery.Scope)
	})

	t.Run("staged_bytes_and_command_identity", func(t *testing.T) {
		const data = "immutable bytes"
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
		issue := func(method, path, body string, headers map[string]string, want int) (http.Header, []byte) {
			t.Helper()
			req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer test-local-token")
			req.Header.Set("Flame-Revision", protocol.Version)
			req.Header.Set("Flame-Scope", discovery.Scope)
			if method == "POST" {
				req.Header.Set("Idempotency-Key", "staged-content-replay-key")
				req.Header.Set("Accept", "application/json")
				req.Header.Set("Content-Type", "text/plain")
				req.Header.Set("Flame-Purpose", "attachment")
				req.Header.Set("Flame-Filename", "file%20name.txt")
				req.Header.Set("Flame-SHA256", digest)
			}
			for k, v := range headers {
				req.Header.Set(k, v)
			}
			response, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			encoded, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != want {
				t.Fatalf("%s %s: got %d %s, want %d", method, path, response.StatusCode, encoded, want)
			}
			return response.Header, encoded
		}
		issue("POST", "/content", "altered", nil, 422)
		issue("POST", "/content", data, map[string]string{"Flame-Filename": "..%2Ffile"}, 422)
		h, first := issue("POST", "/content", data, nil, 201)
		var decision protocol.ContentDecision
		if err := json.Unmarshal(first, &decision); err != nil {
			t.Fatal(err)
		}
		if decision.State != "done" || decision.Value.Ref == "" || decision.Value.Name != "file name.txt" || decision.Receipt.RequestID != h.Get("X-Request-Id") || decision.Receipt.Scope != discovery.Scope ||
			decision.Receipt.Method != "content.stage" || decision.Value.SHA256 != digest {
			t.Fatalf("invalid receipt: %s", first)
		}
		_, retry := issue("POST", "/content", data, nil, 200)
		if string(first) != string(retry) {
			t.Fatalf("retry changed the receipt: %s", retry)
		}
		issue("POST", "/content", data, map[string]string{"Flame-Purpose": "restore"}, 409)
		path := "/content/" + decision.Value.Ref
		full, got := issue("GET", path, "", nil, 200)
		etag := full.Get("ETag")
		if string(got) != data || full.Get("Flame-SHA256") != digest || etag == "" || !strings.HasPrefix(full.Get("Content-Disposition"), "attachment") {
			t.Fatalf("invalid download %s %v", got, full)
		}
		issue("GET", path, "", map[string]string{"If-None-Match": etag, "Flame-Scope": testsupport.AlternateIdempotencyNamespace}, 409)
		issue("GET", path, "", map[string]string{"If-None-Match": etag, "Authorization": "Bearer wrong"}, 401)
		issue("GET", path, "", map[string]string{"If-None-Match": etag, "Range": "bytes=99-"}, 304)
		_, suffix := issue("GET", path, "", map[string]string{"Range": "bytes=-5", "If-Range": etag}, 206)
		if string(suffix) != "bytes" {
			t.Fatalf("wrong suffix: %q", suffix)
		}
		issue("GET", path, "", map[string]string{"Range": "bytes=-5", "If-Range": "W/" + etag}, 200)
		issue("GET", path, "", map[string]string{"Range": "bytes=0-4,7-8"}, 416)
		issue("GET", path, "", map[string]string{"Range": "bytes=99-"}, 416)
		issue("GET", path+"x", "", nil, 410)
	})

	t.Run("empty_upload_is_one_command_across_bindings", func(t *testing.T) {
		ctx := t.Context()
		remote := remoteTestClient(t, server.URL)
		upload := protocol.Upload{
			Key: "empty-content-upload-key", Scope: discovery.Scope,
			Purpose: protocol.ContentAttachment, Name: "empty.txt", MediaType: "text/plain",
		}
		local, err := rt.StageContent(ctx, upload)
		if err != nil {
			t.Fatal(err)
		}
		upload.Data = []byte{}
		replay, err := remote.StageContent(ctx, upload)
		if err != nil {
			t.Fatal(err)
		}
		if local.Value.Bytes != "0" || local.Value.SHA256 != protocol.ContentDigest(nil) || !reflect.DeepEqual(local, replay) {
			t.Fatalf("empty upload changed across bindings: %+v and %+v", local, replay)
		}
		for _, read := range []func(context.Context, protocol.Content) ([]byte, error){rt.ReadContent, remote.ReadContent} {
			data, err := read(ctx, local.Value)
			if err != nil || len(data) != 0 {
				t.Fatalf("empty content: %d bytes, %v", len(data), err)
			}
			missing := local.Value
			missing.Ref += "x"
			if _, err := read(ctx, missing); !errors.Is(err, protocol.ErrContentGone) {
				t.Fatalf("missing content: %v", err)
			}
		}
	})

	t.Run("upload_refusals_preserve_public_categories", func(t *testing.T) {
		ctx := t.Context()
		remote := remoteTestClient(t, server.URL)
		for _, stage := range []func(context.Context, protocol.Upload) (*protocol.ContentDecision, error){rt.StageContent, remote.StageContent} {
			upload := protocol.Upload{Key: "invalid-content-upload-key", Scope: discovery.Scope, Purpose: protocol.ContentFile, MediaType: "text/plain"}
			if _, err := stage(ctx, upload); !errors.Is(err, protocol.ErrPurposeForbidden) {
				t.Fatalf("invalid upload purpose: %v", err)
			}
			upload.Purpose = protocol.ContentAttachment
			upload.Name = "../notes.txt"
			if _, err := stage(ctx, upload); !errors.Is(err, protocol.ErrInvalidParams) {
				t.Fatalf("invalid file name: %v", err)
			}
		}
	})

	t.Run("content_authority_is_shared_by_local_and_network_bindings", func(t *testing.T) {
		// A content response may be larger than an entire RPC envelope.
		const maxMessageBytes = 1 << 20
		remote := testsupport.Must(runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{
			Endpoint: server.URL, Token: "test-local-token", MaxMessageBytes: maxMessageBytes,
		}))
		t.Cleanup(func() {
			if err := remote.Close(); err != nil {
				t.Error(err)
			}
		})
		payload := append(bytes.Repeat([]byte(" "), maxMessageBytes), '{', '}')
		upload := protocol.Upload{Key: "binding-shared-upload-key", Scope: discovery.Scope, Purpose: "restore", MediaType: "application/json", Name: "file name.json", Data: payload}
		sent, err := remote.StageContent(t.Context(), upload)
		if err != nil {
			t.Fatal(err)
		}
		again, err := rt.StageContent(t.Context(), upload)
		if err != nil {
			t.Fatal(err)
		}
		if sent.Value != again.Value || sent.Receipt.RequestID != again.Receipt.RequestID {
			t.Fatal("bindings published two receipts")
		}
		if sent.Receipt.LookupUntil.Sub(sent.Receipt.DecidedAt).Milliseconds() < discovery.Limits.ReceiptMs {
			t.Fatalf("receipt expires before the published retention period: %+v", sent.Receipt)
		}
		changed := upload
		changed.Data = []byte("different content")
		assertRecorded := func(request protocol.Upload, want error) {
			t.Helper()
			_, err := remote.StageContent(t.Context(), request)
			refusal, ok := errors.AsType[protocol.Failure](err)
			if !errors.Is(err, want) || errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) ||
				!runtimeclient.Dispatched(err) || !ok || !refusal.Recorded() {
				t.Fatalf("upload error = %v, want the recorded refusal %v", err, want)
			}
		}
		assertRecorded(changed, protocol.ErrKeyConflict)
		retired := upload
		retired.Key = "retired-before-staging"
		options := protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: "fence-an-upload-before-staging"}
		if _, err := rt.RetireCommand(t.Context(), protocol.RetireCommandRequest{Key: retired.Key}, options); err != nil {
			t.Fatal(err)
		}
		assertRecorded(retired, protocol.ErrCommandRetired)
		for _, read := range []func(context.Context, protocol.Content) ([]byte, error){rt.ReadContent, remote.ReadContent} {
			data, err := read(t.Context(), again.Value)
			if err != nil || !bytes.Equal(data, payload) {
				t.Fatalf("read %d bytes, want %d: %v", len(data), len(payload), err)
			}
			wrong := again.Value
			wrong.SHA256 = protocol.ContentDigest(changed.Data)
			if _, err := read(t.Context(), wrong); err == nil {
				t.Fatal("read content with the wrong digest")
			}
			wrong = again.Value
			wrong.Bytes = "1"
			if _, err := read(t.Context(), wrong); err == nil {
				t.Fatal("read content with the wrong length")
			}
		}
	})

	t.Run("session_watch_follows_committed_views_across_bindings_and_disconnects", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		remote := remoteTestClient(t, server.URL)
		command := func(key string) protocol.CommandOptions {
			return protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: key}
		}
		session, err := rt.CreateSession(ctx, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "before"}}, command("session-watch-create-view"))
		if err != nil {
			t.Fatal(err)
		}
		request := protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: session.ID}}
		opened, events, err := rt.WatchSession(ctx, request)
		if err != nil || opened.Info.ID != session.ID {
			t.Fatalf("session baseline = %+v, %v", opened, err)
		}
		// Deliberately write after opening and before the first iterator read.
		updated, err := remote.UpdateSession(ctx, protocol.UpdateSessionRequest{
			SessionID: session.ID, Version: session.Version, Title: new("after"),
		}, command("session-watch-update-title"))
		if err != nil {
			t.Fatal(err)
		}
		next, stop := iter.Pull2(events)
		first, err, ok := next()
		stop()
		if err != nil || !ok || first.Change == nil || first.Change.Info.Title != updated.Title {
			t.Fatalf("committed title = %+v, %v", first, err)
		}
		pinned, err := rt.SetFavorite(ctx, protocol.SetFavoriteRequest{SessionID: session.ID, Preferences: protocol.Preferences{
			Version: session.Preferences.Version, Favorite: true,
		}}, command("session-watch-set-favorite"))
		if err != nil {
			t.Fatal(err)
		}
		again, stream, err := remote.WatchSession(ctx, request)
		if err != nil || again.Info.Preferences != *pinned || again.Info.Title != updated.Title {
			t.Fatalf("observing again missed a change: %+v, %v", again, err)
		}
		read, closeStream := iter.Pull2(stream)
		defer closeStream()
		current, err := remote.GetSessionSnapshot(ctx, request.GetSessionSnapshotRequest)
		if err != nil || !reflect.DeepEqual(current, again) {
			t.Fatalf("snapshot and watch diverged: %+v, %v", current, err)
		}
		if _, err := rt.DeleteSession(ctx, protocol.DeleteSessionRequest{SessionKey: protocol.SessionKey{SessionID: session.ID, HistoryID: session.HistoryID}, Version: updated.Version}, command("session-watch-delete-session")); err != nil {
			t.Fatal(err)
		}
		last, err, ok := read()
		if err != nil || !ok || last.Reset == nil || last.Reset.Reason != protocol.ResetDeleted {
			t.Fatalf("deleted session reset = %+v, %v", last, err)
		}
		if _, err, ok := read(); err != nil || ok {
			t.Fatalf("stream survived deletion: %v", err)
		}
	})

	t.Run("command_lookup_and_retirement_share_one_key_across_delivery_paths", func(t *testing.T) {
		ctx := t.Context()
		remote := remoteTestClient(t, server.URL)
		query := func(key string, expected protocol.LookupState) *protocol.CommandLookup {
			t.Helper()
			result, err := remote.GetCommand(ctx, protocol.GetCommandRequest{Key: key})
			if err != nil || result.State != expected {
				t.Fatalf("lookup %q = %+v, %v; want %s", key, result, err, expected)
			}
			return result
		}
		options := protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: "create-in-other-window"}
		if _, err := rt.CreateSession(ctx, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "No command identity"}}, protocol.CommandOptions{}); !errors.Is(err, protocol.ErrInvalidParams) {
			t.Fatalf("local session creation without a command identity: %v", err)
		}
		query(options.IdempotencyKey, "absent")
		waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		waiter := make(chan error, 1)
		go func() {
			lookup, err := remote.GetCommand(waitCtx, protocol.GetCommandRequest{Key: options.IdempotencyKey, WaitMs: discovery.Limits.WaitMs})
			if err == nil && (lookup == nil || lookup.State != "accepted" || lookup.Receipt == nil || lookup.Receipt.Key != options.IdempotencyKey) {
				err = fmt.Errorf("unexpected lookup after commit: %+v", lookup)
			}
			waiter <- err
		}()
		session, err := rt.CreateSession(ctx, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Command lookup"}}, options)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := rt.DeleteSession(ctx, protocol.DeleteSessionRequest{SessionKey: protocol.SessionKey{SessionID: session.ID, HistoryID: session.HistoryID}, Version: session.Version}, protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: "cleanup-command-lookup-session"}); err != nil {
				t.Error(err)
			}
		}()
		if err := <-waiter; err != nil {
			t.Fatalf("waiter missed a commit from the other binding: %v", err)
		}
		result := query(options.IdempotencyKey, "accepted")
		var stored protocol.SessionInfo
		if result.Decision == nil || result.Receipt == nil || result.Receipt.Method != "sessions.create" || result.Receipt.RequestID == "" || result.Decision.Receipt.Key != options.IdempotencyKey ||
			json.Unmarshal(result.Decision.Value, &stored) != nil || stored.ID != session.ID {
			t.Fatalf("lost original result: %+v", result)
		}
		omitted := false
		metadata, err := remote.GetCommand(ctx, protocol.GetCommandRequest{Key: options.IdempotencyKey, IncludeResult: &omitted})
		if err != nil || metadata.Decision != nil || metadata.Body.State != "notRequested" || metadata.Receipt.RequestID != result.Receipt.RequestID {
			t.Fatalf("metadata-only lookup = %+v, %v", metadata, err)
		}
		retire := protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: "fence-a-late-message-001"}
		late := protocol.RetireCommandRequest{Key: "late-replay-after-retire"}
		fence, err := remote.RetireCommand(ctx, late, retire)
		if err != nil || fence.Prior != "absent" {
			t.Fatalf("retirement %+v, %v", fence, err)
		}
		again, err := rt.RetireCommand(ctx, late, retire)
		if err != nil || *again != *fence {
			t.Fatalf("retirement replay %+v, %v", again, err)
		}
		query(late.Key, "retired")
		options.IdempotencyKey = late.Key
		if _, err := rt.CreateSession(ctx, protocol.CreateSessionRequest{}, options); !errors.Is(err, protocol.ErrCommandRetired) {
			t.Fatalf("late dispatch = %v", err)
		}
		if _, err := remote.StageContent(ctx, protocol.Upload{Scope: discovery.Scope, Key: late.Key, Purpose: "attachment", MediaType: "text/plain", Data: []byte("late")}); err == nil {
			t.Fatal("content upload reused retired key")
		}
		query(late.Key, "retired")
	})

	t.Run("discovery_and_transport_admission", func(t *testing.T) {
		const describe = `{"jsonrpc":"2.0","id":"first","method":"runtime.describe","params":{}}`
		const create = `{"jsonrpc":"2.0","id":"write","method":"sessions.create","params":{"_command":{"key":"standalone-command-intent"}}}`
		scope := discovery.Scope
		for _, tc := range []struct {
			path, revision, scope, body, accept string
			status, rpcCode                     int
		}{
			{"/rpc", protocol.Version, "", describe, "application/json", 200, 0},
			{"/rpc", protocol.Version, scope, `{"jsonrpc":"2.0","id":"unkeyed","method":"sessions.create","params":{}}`, "application/json", 200, -32602},
			{"/rpc", protocol.Version, scope, `{"jsonrpc":"2.0","id":"keyed","method":"sessions.list","params":{"_command":{"key":"query-with-command-key"}}}`, "application/json", 200, -32602},
			{"/rpc", "", "", describe, "application/json", 409, 0},
			{"/rpc", "old", "", describe, "application/json", 409, 0},
			{"/rpc", protocol.Version, "", create, "application/json", 409, 0},
			{"/rpc", protocol.Version, testsupport.AlternateIdempotencyNamespace, create, "application/json", 409, 0},
			{"/rpc", protocol.Version, scope, create, "text/event-stream, application/json", 406, 0},
			{"/rpc", protocol.Version, scope, `{"jsonrpc":"2.0","method":"sessions.create","params":{}}`, "application/json", 200, -32600},
			{"/rpc", protocol.Version, scope, "[" + create + "]", "application/json", 200, -32600},
			{"/rpc?unused=1", protocol.Version, scope, create, "application/json", 400, 0},
			{"/v2/rpc", protocol.Version, scope, create, "application/json", 404, 0},
		} {
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+tc.path, strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer test-local-token")
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept", tc.accept)
			if tc.scope != "" {
				request.Header.Set("Flame-Scope", tc.scope)
			}
			if tc.revision != "" {
				request.Header.Set("Flame-Revision", tc.revision)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			if tc.rpcCode != 0 {
				var reply struct {
					Error struct {
						Code int `json:"code"`
					} `json:"error"`
				}
				if err := json.UnmarshalRead(response.Body, &reply); err != nil || reply.Error.Code != tc.rpcCode {
					t.Errorf("invalid command envelope: %+v, %v", reply, err)
				}
			}
			if err := response.Body.Close(); err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != tc.status {
				t.Errorf("%+v: got http %d", tc, response.StatusCode)
			}
			if tc.status == 200 && (response.Header.Get("Flame-Scope") != scope || response.Header.Get("Flame-Revision") != protocol.Version || response.Header.Get("X-Request-Id") == "") {
				t.Errorf("missing connection identity on discovery: %v", response.Header)
			}
		}
		page, err := rt.ListSessions(t.Context(), protocol.ListSessionsRequest{})
		if err != nil || len(page.Data) != 0 {
			t.Fatalf("refused requests wrote sessions: %v, %v", page, err)
		}
	})

	t.Run("embedded_and_remote_queries", func(t *testing.T) {
		remote := remoteTestClient(t, server.URL)
		expected, err := rt.ListProviders(t.Context(), protocol.ListProvidersRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if len(expected.Data) == 0 {
			t.Fatal("the installed provider catalog is empty")
		}
		encode, err := json.Marshal(expected, json.Deterministic(true))
		if err != nil {
			t.Fatal(err)
		}
		for name, query := range map[string]func(string, jsontext.Value) (jsontext.Value, error){
			"embedded": func(name string, input jsontext.Value) (jsontext.Value, error) {
				return rt.QueryJSON(t.Context(), name, input)
			},
			"remote": func(name string, input jsontext.Value) (jsontext.Value, error) {
				return remote.QueryJSON(t.Context(), name, input)
			},
		} {
			t.Run(name, func(t *testing.T) {
				result, err := query("providers.list", jsontext.Value(`{}`))
				if err != nil || string(result) != string(encode) {
					t.Fatalf("declarative view projection = %s, %v; want %s", result, err, encode)
				}
				if _, err := query("providers.update", jsontext.Value(`{"provider":"anthropic"}`)); !errors.Is(err, protocol.ErrMethodNotFound) {
					t.Fatalf("view query admitted a command: %v", err)
				}
			})
		}
	})

	t.Run("local_cause_and_public_problem", func(t *testing.T) {
		remote := remoteTestClient(t, server.URL)
		workspace := t.TempDir()
		const link = "unresolvable-link"
		if err := os.Symlink(link, filepath.Join(workspace, link)); err != nil {
			t.Fatal(err)
		}
		resolved, err := rt.ResolveWorkspace(t.Context(), protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: workspace}})
		if err != nil {
			t.Fatal(err)
		}
		request := protocol.ListFilesRequest{WorkspaceID: resolved.ID, Directory: link}

		_, err = rt.ListFiles(t.Context(), request)
		if !errors.Is(err, protocol.ErrInternal) || !errors.Is(err, syscall.ELOOP) {
			t.Fatalf("local file listing lost the filesystem cause: %v", err)
		}
		localFailure, ok := errors.AsType[protocol.Failure](err)
		if !ok {
			t.Fatalf("local file listing did not return a protocol failure: %v", err)
		}
		public := localFailure.Problem()
		if public.Code != protocol.ProblemInternalError || strings.Contains(public.Message, link) {
			t.Fatalf("local file listing projected an invalid public problem: %+v", public)
		}

		_, err = remote.ListFiles(t.Context(), request)
		wireFailure, ok := errors.AsType[protocol.Failure](err)
		if !ok || !errors.Is(err, protocol.ErrInternal) || errors.Is(err, syscall.ELOOP) {
			t.Fatalf("remote file listing did not return the public failure: %v", err)
		}
		if wire := wireFailure.Problem(); wire.Code != public.Code || wire.Message != public.Message {
			t.Fatalf("remote file listing changed the public problem: %+v", wire)
		}
	})

	t.Run("refusal_before_discovery_when_a_retained_command_names_a_different_scope", func(t *testing.T) {
		remote := remoteTestClient(t, server.URL)
		_, err := remote.CreateSession(t.Context(), protocol.CreateSessionRequest{}, protocol.CommandOptions{
			IdempotencyKey: "a-command-for-another-runtime", IdempotencyNamespace: testsupport.AlternateIdempotencyNamespace,
		})
		if !errors.Is(err, protocol.ErrScopeMismatch) || errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
			t.Fatalf("scope mismatch: %v", err)
		}
	})

	t.Run("definitive_unauthorized_refusal", func(t *testing.T) {
		client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{
			Endpoint: server.URL,
			Token:    "incorrect-test-token",
		})
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		_, err = client.CreateSession(t.Context(), protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "refused before admission"}}, protocol.CommandOptions{
			IdempotencyKey:       "fixture-command-refused-command",
			IdempotencyNamespace: discovery.Scope,
		})
		var refusal *runtimeclient.TransportError
		if !errors.As(err, &refusal) || refusal.StatusCode != http.StatusUnauthorized || refusal.RequestID == "" ||
			errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
			t.Fatalf("HTTP refusal = %v, want a definitive unauthorized response with its request ID", err)
		}
	})

	t.Run("close_waits_for_admitted_transport", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := remoteTestClient(t, server.URL)
			entered, release := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{
				GetConn: func(string) {
					close(entered)
					<-release
				},
			})
			request := make(chan error, 1)
			go func() {
				_, err := client.Discover(ctx)
				request <- err
			}()
			<-entered
			closed := make(chan struct{})
			go func() {
				if err := client.Close(); err != nil {
					t.Error(err)
				}
				close(closed)
			}()
			synctest.Wait()
			select {
			case <-closed:
				t.Error("client closed while an admitted call was still inside the HTTP transport")
			default:
			}
			unblock()
			if err := <-request; !errors.Is(err, runtimeclient.ErrClosed) {
				t.Fatalf("admitted call after client shutdown = %v, want closed", err)
			}
			<-closed
		})
	})

	t.Run("independent_ownership_and_shared_receipts", func(t *testing.T) {
		first := remoteTestClient(t, server.URL)
		second := remoteTestClient(t, server.URL)
		options := protocol.CommandOptions{IdempotencyKey: "fixture-command-shared-create", IdempotencyNamespace: discovery.Scope}
		request := protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "shared session"}}
		invalid := options
		invalid.IdempotencyKey = "shared create"
		if _, err := first.CreateSession(t.Context(), request, invalid); !errors.Is(err, protocol.ErrInvalidParams) || errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
			t.Fatalf("remote command key = %v, want definitive refusal", err)
		}
		if _, err := rt.CreateSession(t.Context(), request, invalid); !errors.Is(err, protocol.ErrInvalidParams) {
			t.Fatalf("local command key = %v, want refusal", err)
		}
		sessions, err := rt.ListSessions(t.Context(), protocol.ListSessionsRequest{})
		if err != nil || len(sessions.Data) != 0 {
			t.Fatalf("invalid command key changed Sessions = (%+v, %v)", sessions, err)
		}
		created, err := first.CreateSession(t.Context(), request, options)
		if err != nil {
			t.Fatal(err)
		}
		replayed, err := second.CreateSession(t.Context(), request, options)
		if err != nil || replayed.ID != created.ID {
			t.Fatalf("cross-client replay = (%+v, %v), want %s", replayed, err, created.ID)
		}
		_, events, err := first.WatchRuntime(t.Context(), protocol.WatchRuntimeRequest{
			Topics: []protocol.Topic{{Name: protocol.TopicSessions}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
		for _, err := range events {
			if !errors.Is(err, runtimeclient.ErrClosed) {
				t.Fatalf("closed client stream error = %v", err)
			}
		}
		if _, err := first.Discover(t.Context()); !errors.Is(err, runtimeclient.ErrClosed) {
			t.Fatalf("closed client discovery = %v", err)
		}
		if _, err := rt.Discover(t.Context()); err != nil {
			t.Fatalf("closing client stopped Runtime: %v", err)
		}
		if got, err := second.GetSession(t.Context(), protocol.GetSessionRequest{SessionID: created.ID}); err != nil || got.ID != created.ID {
			t.Fatalf("surviving client = (%+v, %v)", got, err)
		}

		options.IdempotencyNamespace = testsupport.AlternateIdempotencyNamespace
		if _, err := second.CreateSession(t.Context(), request, options); !errors.Is(err, protocol.ErrScopeMismatch) || errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
			t.Fatalf("store fence = %v", err)
		}
		if _, err = second.ListRuns(t.Context(), protocol.ListRunsRequest{IncludeChildren: true}); err != nil {
			t.Fatalf("child enumeration on the verified connection: %v", err)
		}
	})
}

func testResponseAcknowledgements(t *testing.T, host http.Handler, scope string) {
	for _, withInput := range []bool{false, true} {
		t.Run(fmt.Sprintf("input_%t", withInput), func(t *testing.T) {
			const runID = "run_fixture"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Method") != "runs.respond" {
					host.ServeHTTP(w, r)
					return
				}
				var request struct {
					ID string `json:"id"`
				}
				if err := json.UnmarshalRead(r.Body, &request); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				result := protocol.Responded{RootRunID: runID, Resolutions: []protocol.ResolvedRequest{{
					RequestID: "req_item_question", ItemID: "item_question",
					Resolution: protocol.Resolution{ResolvedBy: protocol.ResolvedByOwner, Decision: protocol.DecisionAnswer, At: time.Unix(10, 0).UTC(), Values: []question.Value{{Text: "yes"}}},
				}}}
				if !withInput {
					result.Delivery = &protocol.Delivery{UserItemID: "item_unrequested", RootRunID: runID, Origin: protocol.DeliveryResponse, Sequence: "1", AcceptedAt: time.Unix(10, 0).UTC(), Disposition: protocol.InputPending, Observation: protocol.ObservationPending}
				}
				value, err := json.Marshal(result)
				if err != nil {
					t.Error(err)
					return
				}
				body, err := json.Marshal(struct {
					Version string                   `json:"jsonrpc"`
					ID      string                   `json:"id"`
					Result  protocol.CommandDecision `json:"result"`
				}{"2.0", request.ID, protocol.CommandDecision{
					State: "done", Value: value, Receipt: protocol.Receipt{
						Scope: scope, Method: "runs.respond", Key: "fixture-command-resume-response", RequestID: "test-original", DecidedAt: time.Unix(10, 0).UTC(),
					},
				}})
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				w.Header().Set("Flame-Revision", protocol.Version)
				w.Header().Set("Flame-Scope", r.Header.Get("Flame-Scope"))
				w.Header().Set("Content-Type", protocol.RPCDocumentMediaType)
				if _, err := w.Write(body); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(server.Close)
			client := remoteTestClient(t, server.URL)
			request := protocol.RespondRunRequest{SessionKey: protocol.SessionKey{SessionID: "ses_fixture", HistoryID: "hist_fixture"}, RootRunID: runID, Condition: "fixture", Answers: []protocol.Answer{{RequestID: "req_item_question", Decision: protocol.DecisionAnswer, Values: []question.Value{{Text: "yes"}}}}}
			if withInput {
				request.Input = []protocol.InputBlock{{Kind: protocol.InputText, Text: "additional input"}}
			}
			result, err := client.RespondRun(t.Context(), request, protocol.CommandOptions{
				IdempotencyKey: "fixture-command-resume-response", IdempotencyNamespace: scope,
			})
			if result != nil || !errors.Is(err, protocol.ErrInvalidResponse) || !errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
				t.Fatalf("Resume acknowledgement = (%+v, %v)", result, err)
			}
		})
	}
}

func TestClientChecksRevisionBeforeSendingCredentialsOrCommands(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/info" || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Flame-Scope") != "" {
			t.Errorf("unexpected request before revision agreement: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.MarshalWrite(w, protocol.RuntimeInfo{Product: "flame", Revision: "unknown", Build: "test"}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	client := remoteTestClient(t, server.URL)
	_, err := client.CreateSession(t.Context(), protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "never sent"}}, protocol.CommandOptions{IdempotencyKey: "revision-before-command", IdempotencyNamespace: testsupport.AlternateIdempotencyNamespace})
	if !errors.Is(err, protocol.ErrRevisionMismatch) || errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
		t.Fatalf("invalid revision classified as a dispatched command: %v", err)
	}
}

func TestClientDoesNotFollowRedirectsOrTransmitCredentials(t *testing.T) {
	var forwarded atomic.Int32
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { forwarded.Add(1) }))
	t.Cleanup(destination.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(server.Close)
	client := remoteTestClient(t, server.URL)
	_, err := client.Discover(t.Context())
	var failure *runtimeclient.TransportError
	if !errors.As(err, &failure) || failure.StatusCode != http.StatusTemporaryRedirect || forwarded.Load() != 0 {
		t.Fatalf("redirect = %v, forwarded = %d", err, forwarded.Load())
	}
	if strings.Contains(err.Error(), "test-local-token") {
		t.Fatalf("credential in error: %v", err)
	}
}

func remoteTestClient(t *testing.T, endpoint string) *runtimeclient.Client {
	t.Helper()
	client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{Endpoint: endpoint, Token: "test-local-token"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	return client
}
