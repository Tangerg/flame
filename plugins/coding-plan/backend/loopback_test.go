package main

import (
	"net/http"
	"net/netip"
	"os"
	"testing"
)

// The Runtime integration test installs this test binary and supplies a
// loopback listener. Only the HTTP transport differs from the shipped unit.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "serve-loopback" {
		address := netip.MustParseAddrPort(os.Args[2])
		if !address.Addr().IsLoopback() {
			panic("expected loopback listener")
		}
		http.DefaultTransport = loopback{address.String(), &http.Transport{}}
		main()
		return
	}
	os.Exit(m.Run())
}

type loopback struct {
	address   string
	transport *http.Transport
}

func (l loopback) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host == "" {
		panic("unexpected upstream destination")
	}
	local := req.Clone(req.Context())
	local.URL.Scheme = "http"
	local.URL.Host = l.address
	local.Host = req.URL.Host
	return l.transport.RoundTrip(local)
}
