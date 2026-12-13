package main

import (
	"bytes"
	json "encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/plugins/a2a/internal/wire"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/a2aproject/a2a-go/v2/a2a"
	a2alog "github.com/a2aproject/a2a-go/v2/log"
)

func TestHTTPJSONGatewayQuerySurvivesTaskBindingRestart(t *testing.T) {
	const taskID = "gateway-task"
	const contextID = "gateway-context"
	gatewayQuery := url.Values{"tenant-route": {"blue", "us west"}}
	task := a2a.Task{ID: taskID, ContextID: contextID, Status: a2a.TaskStatus{State: a2a.TaskStateWorking}}
	var cards, sends, reads, cancels atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var response any
		expectedQuery := gatewayQuery
		switch r.Method + " " + r.URL.Path {
		case "GET /card":
			path := "/gateway?" + gatewayQuery.Encode()
			if cards.Add(1) > 1 {
				path = "/replacement?tenant-route=other"
			}
			response = a2a.AgentCard{SupportedInterfaces: []*a2a.AgentInterface{{
				URL: "http://" + r.Host + path, ProtocolBinding: a2a.TransportProtocolHTTPJSON, ProtocolVersion: a2a.Version,
			}}}
			expectedQuery = url.Values{}
		case "POST /gateway/message:send":
			sends.Add(1)
			response = struct {
				Task a2a.Task `json:"task"`
			}{task}
		case "GET /gateway/tasks/" + taskID:
			reads.Add(1)
			expectedQuery = url.Values{"tenant-route": gatewayQuery["tenant-route"], "historyLength": {"0"}}
			response = task
		case "POST /gateway/tasks/" + taskID + ":cancel":
			cancels.Add(1)
			cancelled := task
			cancelled.Status.State = a2a.TaskStateCanceled
			response = cancelled
		default:
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if got := r.URL.Query(); got.Encode() != expectedQuery.Encode() {
			t.Errorf("%s %s query = %v, want %v", r.Method, r.URL.Path, got, expectedQuery)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if err := json.MarshalWrite(w, response); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	path := filepath.Join(t.TempDir(), "a2a.db")
	spec := agentSpec{Name: "remote", CardURL: server.URL + "/card"}
	c := newTestConnector(t, path, spec)
	contracts := testContracts(t)
	send, err := callAgentCommand(t.Context(), c.send, agentCommand(t, contracts.Send.Method().Name(), "original", inputValue(t, wire.SendRequest{Agent: spec.Name, Message: "work"})))
	if err != nil || send.TaskID != taskID || send.ContextID != contextID {
		t.Fatalf("send: %+v %v", send, err)
	}
	if err := c.db.Close(); err != nil {
		t.Fatal(err)
	}
	c = newTestConnector(t, path, spec)
	request := wire.TaskRequest{RequestID: send.RequestID}
	status, err := c.status(t.Context(), request)
	if err != nil || status.State != string(a2a.TaskStateWorking) || status.TaskID != taskID || status.ContextID != contextID {
		t.Fatalf("status: %+v %v", status, err)
	}
	cancel, err := callAgentCommand(t.Context(), c.cancel, agentCommand(t, contracts.Cancel.Method().Name(), "cancel", inputValue(t, request)))
	if err != nil || cancel.State != string(a2a.TaskStateCanceled) || cancel.TaskID != taskID || cancel.ContextID != contextID {
		t.Fatalf("cancel: %+v %v", cancel, err)
	}
	if cards.Load() != 1 || sends.Load() != 1 || reads.Load() != 1 || cancels.Load() != 1 {
		t.Fatalf("unexpected calls: cards=%d sends=%d reads=%d cancels=%d", cards.Load(), sends.Load(), reads.Load(), cancels.Load())
	}
}

func TestDiscoveryKeepsRejectedGatewayQueryPrivate(t *testing.T) {
	const privateQueryValue = "private-route-fixture"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/card" {
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		origin := "http://" + r.Host
		card := a2a.AgentCard{SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface("https://unapproved.invalid/rpc?gateway="+privateQueryValue, a2a.TransportProtocolHTTPJSON),
			a2a.NewAgentInterface(origin+"/rpc?historyLength=1", a2a.TransportProtocolHTTPJSON),
			nil,
			a2a.NewAgentInterface(origin+"/rpc", a2a.TransportProtocolJSONRPC),
		}}
		if err := json.MarshalWrite(w, card); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	configured, err := newAgent(agentSpec{Name: "remote", CardURL: server.URL + "/card"})
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	ctx := a2alog.AttachLogger(t.Context(), slog.New(slog.NewTextHandler(&logs, nil)))
	client, selected, err := configured.discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Destroy(); err != nil {
		t.Fatal(err)
	}
	if selected.URL != server.URL+"/rpc" {
		t.Fatalf("unexpected selection: %s", selected.URL)
	}
	if strings.Contains(logs.String(), privateQueryValue) {
		t.Fatal("SDK logged the rejected endpoint's private query")
	}
}

// endpointAttack is one way a remote agent card tries to route a command to an
// endpoint the user did not approve.
type endpointAttack struct {
	name string
	// redirectsCard serves the card itself through a redirect.
	redirectsCard bool
	// externalRPC advertises an RPC endpoint on another origin.
	externalRPC bool
	// redirectsRPC approves the external origin, so the command is dispatched
	// before the RPC endpoint redirects it.
	redirectsRPC bool
}

var endpointAttacks = []endpointAttack{
	{name: "card redirect", redirectsCard: true},
	{name: "RPC origin", externalRPC: true},
	{name: "RPC redirect", redirectsRPC: true},
}

func TestEndpointAuthorityAndRedirectsAreEnforcedBeforeFollowing(t *testing.T) {
	for _, attack := range endpointAttacks {
		t.Run(attack.name, func(t *testing.T) {
			var externalCalls, rpcCalls atomic.Int32
			external := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { externalCalls.Add(1) }))
			defer external.Close()
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/card" {
					if attack.redirectsCard {
						http.Redirect(w, r, external.URL, http.StatusFound)
						return
					}
					endpoint := server.URL + "/rpc"
					if attack.externalRPC {
						endpoint = external.URL
					}
					if err := json.MarshalWrite(w, a2a.AgentCard{SupportedInterfaces: []*a2a.AgentInterface{{URL: endpoint, ProtocolBinding: a2a.TransportProtocolJSONRPC, ProtocolVersion: a2a.Version}}}); err != nil {
						t.Error(err)
					}
					return
				}
				rpcCalls.Add(1)
				http.Redirect(w, r, external.URL, http.StatusTemporaryRedirect)
			}))
			defer server.Close()
			spec := agentSpec{Name: "remote", CardURL: server.URL + "/card"}
			if attack.redirectsRPC {
				spec.AllowedRPCOrigins = []string{external.URL}
			}
			c := newTestConnector(t, filepath.Join(t.TempDir(), "a2a.db"), spec)
			contracts := testContracts(t)
			input := inputValue(t, wire.SendRequest{Agent: "remote", Message: "work"})
			_, err := callAgentCommand(t.Context(), c.send, agentCommand(t, contracts.Send.Method().Name(), "request", input))
			if err == nil {
				t.Fatal("unauthorized routing was accepted")
			}
			_, retryErr := callAgentCommand(t.Context(), c.send, agentCommand(t, contracts.Send.Method().Name(), "request", input))
			if attack.redirectsRPC {
				if !errors.Is(retryErr, pluginstorage.ErrCommandUnconfirmed) || rpcCalls.Load() != 1 {
					t.Fatalf("redirect lost mutation evidence: %v calls=%d", retryErr, rpcCalls.Load())
				}
			} else if refusal, ok := frame.RefusalOf(retryErr); !ok || refusal.Code != "discovery_failed" || rpcCalls.Load() != 0 {
				t.Fatalf("pre-dispatch refusal: %v calls=%d", retryErr, rpcCalls.Load())
			}
			if externalCalls.Load() != 0 {
				t.Fatal("contacted an unapproved or redirected endpoint")
			}
		})
	}
}
