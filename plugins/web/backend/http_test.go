package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	frame "github.com/Tangerg/frame/sdk/go"

	rpc "github.com/Tangerg/flame/plugins/web/internal/contract"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/httpreq"
)

func httpFixture(t *testing.T, config httpreq.ClientConfig) (*requests, string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "web.db")
	store, err := openStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.db.Close() })
	requests, err := newRequests(store.db, config)
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	return requests, contracts.Request.Method().Name(), path
}

func httpInput(t *testing.T, request httpreq.Request) framevalue.JSON {
	t.Helper()
	input, err := framevalue.EncodeJSON(request)
	if err != nil {
		t.Fatal(err)
	}
	return input
}

func TestHTTPOriginalResultSurvivesRestartWithoutAnotherRequest(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, "original response")
	}))
	t.Cleanup(server.Close)
	requests, method, path := httpFixture(t, httpreq.ClientConfig{
		AllowedHosts:    []string{server.Listener.Addr().String()},
		AllowedNetworks: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
	})
	input := httpInput(t, httpreq.Request{URL: server.URL})
	first, err := requests.execute(httpCommand(t, method, "original", input))
	if err != nil || first.Status != http.StatusOK {
		t.Fatalf("request: %+v %v", first, err)
	}
	if err := requests.db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := openStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.db.Close() })
	restarted, err := newRequests(store.db, httpreq.ClientConfig{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := restarted.execute(httpCommand(t, method, "original", input))
	if err != nil || second.Duration != first.Duration || calls.Load() != 1 {
		t.Fatalf("replay: %+v %v, calls=%d", second, err, calls.Load())
	}
	if text, ok := second.Body.Text(); !ok || text != "original response" {
		t.Fatalf("original body: %+v", second.Body)
	}
	changed := httpInput(t, httpreq.Request{URL: server.URL + "/changed"})
	if _, err := restarted.execute(httpCommand(t, method, "original", changed)); !errors.Is(err, frame.ErrConflict) {
		t.Fatalf("changed request reused identity: %v", err)
	}
	executable, err := restarted.tool(method)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := pluginsdk.ServeTools(toolSummary, []tool.Tool{executable}, pluginstorage.Receipts(store.db))
	if err != nil {
		t.Fatal(err)
	}
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := methods.Receipt.Query(t.Context(), tools, pluginsdk.ReceiptRequest{ID: "original", Method: requestTool, InputDigest: input.Digest()})
	if err != nil || receipt.Result == nil || receipt.Result.FailureKind != "" || calls.Load() != 1 {
		t.Fatalf("original tool receipt: %+v %v, calls=%d", receipt, err, calls.Load())
	}
}

func TestHTTPPolicyRefusalsNeverReachTransport(t *testing.T) {
	for _, test := range []struct {
		name  string
		input httpreq.Request
		hosts []string
	}{
		{name: "no grant", input: httpreq.Request{URL: "https://allowed.test"}},
		{name: "host", hosts: []string{"allowed.test"}, input: httpreq.Request{URL: "https://denied.test"}},
		{name: "port", hosts: []string{"allowed.test"}, input: httpreq.Request{URL: "https://allowed.test:444"}},
		{name: "method", hosts: []string{"allowed.test"}, input: httpreq.Request{URL: "https://allowed.test", Method: httpreq.MethodPOST}},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &http.Client{Transport: httpTransport(func(*http.Request) (*http.Response, error) {
				t.Fatal("policy refusal reached network transport")
				return nil, errors.New("unexpected dispatch")
			})}
			requests, method, _ := httpFixture(t, httpreq.ClientConfig{AllowedHosts: test.hosts, HTTPClient: client})
			_, err := requests.execute(httpCommand(t, method, "refused", httpInput(t, test.input)))
			if _, known := frame.RefusalOf(err); !known {
				t.Fatalf("policy failure is unconfirmed: %v", err)
			}
			if _, known := tool.ClassifyFailure(pluginsdk.RefusedToolFailure(err)); !known {
				t.Fatalf("model policy failure is unconfirmed: %v", err)
			}
		})
	}
}

type httpTransport func(*http.Request) (*http.Response, error)

func (f httpTransport) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestHTTPHostGrantDoesNotAuthorizePrivateAddresses(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}))
	t.Cleanup(server.Close)
	requests, method, _ := httpFixture(t, httpreq.ClientConfig{AllowedHosts: []string{server.Listener.Addr().String()}})
	_, err := requests.execute(httpCommand(t, method, "private-address", httpInput(t, httpreq.Request{URL: server.URL})))
	refusal, refused := frame.RefusalOf(err)
	if !refused || calls.Load() != 0 {
		t.Fatalf("private address was not refused: calls=%d error=%v", calls.Load(), err)
	}
	if strings.Contains(refusal.Message, server.Listener.Addr().String()) {
		t.Fatalf("refusal names the internal address: %q", refusal.Message)
	}
}

func httpCommand(t *testing.T, method, id string, input framevalue.JSON) (context.Context, frame.Invocation, httpreq.Request) {
	t.Helper()
	command, err := frame.NewCommandInvocation(id, method, input)
	if err != nil {
		t.Fatal(err)
	}
	var value httpreq.Request
	if err := input.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return t.Context(), command, value
}
