package runtime

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"

	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestRuntimeClients(t *testing.T) {
	rt := openTestRuntime(t, isolatedConfig(t))
	discovery, err := rt.Discover(t.Context(), protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := rt.endpoint(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	host, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: endpoint, PluginControl: http.NotFoundHandler(), Addr: "127.0.0.1:0", ServerInfo: discovery.ServerInfo,
		Authentication: mustLocalToken(t, "test-local-token"),
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(host.Handler())
	t.Cleanup(server.Close)

	t.Run("embedded and remote queries", func(t *testing.T) {
		remote := remoteTestClient(t, server.URL)
		options := protocol.CallOptions{}
		expected, err := rt.ListProviders(t.Context(), options)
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
				return rt.QueryJSON(t.Context(), name, input, options)
			},
			"remote": func(name string, input jsontext.Value) (jsontext.Value, error) {
				return remote.QueryJSON(t.Context(), name, input, options)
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

	t.Run("local cause and public problem", func(t *testing.T) {
		remote := remoteTestClient(t, server.URL)
		workspace := t.TempDir()
		const link = "unresolvable-link"
		if err := os.Symlink(link, filepath.Join(workspace, link)); err != nil {
			t.Fatal(err)
		}
		request := protocol.ListFilesRequest{Workspace: protocol.WorkspaceRef{Path: workspace}, Path: link}
		options := protocol.CallOptions{}

		_, err := rt.ListWorkspaceFiles(t.Context(), request, options)
		if !errors.Is(err, protocol.ErrInternalError) || !errors.Is(err, syscall.ELOOP) {
			t.Fatalf("local file listing lost the filesystem cause: %v", err)
		}
		localFailure, ok := errors.AsType[protocol.Failure](err)
		if !ok {
			t.Fatalf("local file listing did not return a protocol failure: %v", err)
		}
		public := localFailure.Problem()
		if public.Type != protocol.ProblemInternalError || strings.Contains(public.Detail, link) {
			t.Fatalf("local file listing projected an invalid public problem: %+v", public)
		}

		_, err = remote.ListWorkspaceFiles(t.Context(), request, options)
		wireFailure, ok := errors.AsType[protocol.Failure](err)
		if !ok || !errors.Is(err, protocol.ErrInternalError) || errors.Is(err, syscall.ELOOP) {
			t.Fatalf("remote file listing did not return the public failure: %v", err)
		}
		if wire := wireFailure.Problem(); wire.Type != public.Type || wire.Detail != public.Detail {
			t.Fatalf("remote file listing changed the public problem: %+v", wire)
		}
	})

	t.Run("definitive unauthorized refusal", func(t *testing.T) {
		client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{
			Endpoint: server.URL,
			Token:    "incorrect-test-token",
		})
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		_, err = client.CreateSession(t.Context(), protocol.CreateSessionRequest{Title: "refused before admission"}, protocol.CommandOptions{
			IdempotencyKey:       "refused-command",
			IdempotencyNamespace: discovery.Capabilities.Limits.Idempotency.Namespace,
		})
		var refusal *runtimeclient.TransportError
		if !errors.As(err, &refusal) || refusal.StatusCode != http.StatusUnauthorized || refusal.RequestID == "" ||
			errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
			t.Fatalf("HTTP refusal = %v, want a definitive unauthorized response with its request ID", err)
		}
	})

	t.Run("close waits for admitted transport", func(t *testing.T) {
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
				_, err := client.Discover(ctx, protocol.CallOptions{})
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

	t.Run("independent ownership and shared receipts", func(t *testing.T) {
		first := remoteTestClient(t, server.URL)
		second := remoteTestClient(t, server.URL)
		options := protocol.CommandOptions{IdempotencyKey: "shared-create", IdempotencyNamespace: discovery.Capabilities.Limits.Idempotency.Namespace}
		request := protocol.CreateSessionRequest{Title: "shared session"}
		invalid := options
		invalid.IdempotencyKey = "shared create"
		if _, err := first.CreateSession(t.Context(), request, invalid); !errors.Is(err, protocol.ErrInvalidParams) || errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
			t.Fatalf("remote command key = %v, want definitive refusal", err)
		}
		if _, err := rt.CreateSession(t.Context(), request, invalid); !errors.Is(err, protocol.ErrInvalidParams) {
			t.Fatalf("local command key = %v, want refusal", err)
		}
		sessions, err := rt.ListSessions(t.Context(), protocol.ListSessionsRequest{}, protocol.CallOptions{})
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
		_, events, err := first.SubscribeRuntime(t.Context(), protocol.RuntimeSubscribeRequest{
			Topics: []protocol.RuntimeTopic{protocol.TopicSessionsChanged},
		}, protocol.SubscriptionOptions{})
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
		if _, err := first.Discover(t.Context(), protocol.CallOptions{}); !errors.Is(err, runtimeclient.ErrClosed) {
			t.Fatalf("closed client discovery = %v", err)
		}
		if _, err := rt.Discover(t.Context(), protocol.CallOptions{}); err != nil {
			t.Fatalf("closing client stopped Runtime: %v", err)
		}
		if got, err := second.GetSession(t.Context(), protocol.GetSessionRequest{SessionID: created.ID}, protocol.CallOptions{}); err != nil || got.ID != created.ID {
			t.Fatalf("surviving client = (%+v, %v)", got, err)
		}

		options.IdempotencyNamespace = testsupport.AlternateIdempotencyNamespace
		if _, err := second.CreateSession(t.Context(), request, options); !errors.Is(err, protocol.ErrIdempotencyStoreMismatch) || errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
			t.Fatalf("store fence = %v", err)
		}
		for _, version := range []string{"", "1900-01-01"} {
			options := protocol.CallOptions{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(version)}}
			if _, err := second.Discover(t.Context(), options); !errors.Is(err, protocol.ErrInvalidProtocolVersion) {
				t.Fatalf("remote protocol version %q = %v", version, err)
			}
			if _, err := rt.Discover(t.Context(), options); !errors.Is(err, protocol.ErrInvalidProtocolVersion) {
				t.Fatalf("local protocol version %q = %v", version, err)
			}
		}
		_, err = second.ListRuns(t.Context(), protocol.ListRunsRequest{IncludeDescendants: true}, protocol.CallOptions{
			RequestMeta: protocol.RequestMeta{ClientCapabilities: &protocol.ClientCapabilities{}},
		})
		var problem protocol.Failure
		if !errors.Is(err, protocol.ErrCapabilityNotNeg) || !errors.As(err, &problem) || len(problem.Problem().RequiredCapabilities) == 0 {
			t.Fatalf("capability metadata = %v", err)
		}
	})
}

func TestClientRejectsResumeAcknowledgementsThatChangeInputPresence(t *testing.T) {
	for _, withInput := range []bool{false, true} {
		t.Run(fmt.Sprintf("input_%t", withInput), func(t *testing.T) {
			const runID = "run_fixture"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					ID string `json:"id"`
				}
				if err := json.UnmarshalRead(r.Body, &request); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				result := protocol.ResumeRunResponse{RunID: runID, SegmentID: "seg_fixture"}
				if !withInput {
					result.UserItemID = new("item_unrequested")
				}
				body, err := json.Marshal(struct {
					Version string                     `json:"jsonrpc"`
					ID      string                     `json:"id"`
					Result  protocol.ResumeRunResponse `json:"result"`
				}{"2.0", request.ID, result})
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", protocol.RPCStreamMediaType)
				if _, err := fmt.Fprintf(w, "event: message\ndata: %s\n\n", body); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(server.Close)
			client := remoteTestClient(t, server.URL)
			request := protocol.ResumeRunRequest{RunID: runID, Responses: []protocol.InterruptResponse{{
				ItemID:   "item_question",
				Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"yes"}}},
			}}}
			if withInput {
				request.Input = []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "additional input"}}
			}
			result, _, err := client.ResumeRun(t.Context(), request, protocol.CommandOptions{
				IdempotencyKey: "resume-response", IdempotencyNamespace: "idp_11111111111111111111111111111111",
			})
			if result != nil || !errors.Is(err, protocol.ErrInvalidResponse) || !errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) {
				t.Fatalf("Resume acknowledgement = (%+v, %v)", result, err)
			}
		})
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
	_, err := client.Discover(t.Context(), protocol.CallOptions{})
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

func mustLocalToken(t testing.TB, token string) runtimehttp.Authentication {
	t.Helper()
	authentication, err := runtimehttp.LocalTokenAuthentication(token)
	if err != nil {
		t.Fatal(err)
	}
	return authentication
}
