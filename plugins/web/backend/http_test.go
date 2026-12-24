package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/tools/httpreq"
)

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
			requests, err := newRequests(httpreq.ClientConfig{AllowedHosts: test.hosts, HTTPClient: client})
			if err != nil {
				t.Fatal(err)
			}
			_, err = requests.send(t.Context(), test.input)
			if _, known := frame.RefusalOf(err); !known {
				t.Fatalf("policy failure is not a refusal: %v", err)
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
	requests, err := newRequests(httpreq.ClientConfig{AllowedHosts: []string{server.Listener.Addr().String()}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = requests.send(t.Context(), httpreq.Request{URL: server.URL})
	refusal, refused := frame.RefusalOf(err)
	if !refused || calls.Load() != 0 {
		t.Fatalf("private address was not refused: calls=%d error=%v", calls.Load(), err)
	}
	if strings.Contains(refusal.Message, server.Listener.Addr().String()) {
		t.Fatalf("refusal names the internal address: %q", refusal.Message)
	}
}
