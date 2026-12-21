package main

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
)

func mustDesktopHost(t *testing.T, root string) *DesktopHost {
	t.Helper()
	host, err := newDesktopHost(root, localruntime.DefaultOrigin)
	if err != nil {
		t.Fatal(err)
	}
	return host
}

func mustDesktopDataDirectory(t *testing.T, root string) localruntime.DataDirectory {
	t.Helper()
	directory, err := localruntime.DataDirectoryUnder(root)
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

func TestDesktopHostBootstrapObservesCredentialsCreatedAfterStartup(t *testing.T) {
	home := t.TempDir()
	host := mustDesktopHost(t, home)
	initial, err := host.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if initial.LocalRuntime.LocalToken != "" {
		t.Fatal("bootstrap returned a credential before Runtime created it")
	}
	directory := mustDesktopDataDirectory(t, home)
	if err := os.MkdirAll(directory.Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	token, err := localruntime.OpenToken(directory.LocalTokenPath())
	if err != nil {
		t.Fatal(err)
	}
	observed, err := host.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if observed.LocalRuntime.LocalToken != token.Value() {
		t.Fatal("running Desktop host did not observe the new Runtime credential")
	}
	if err := os.WriteFile(directory.LocalTokenPath(), []byte("invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = host.Bootstrap()
	requireDesktopFailure(t, err, bridge.RuntimeUnavailable)
	replacement := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))
	if err := os.WriteFile(directory.LocalTokenPath(), []byte(replacement), 0o600); err != nil {
		t.Fatal(err)
	}
	observed, err = host.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if observed.LocalRuntime.LocalToken != replacement {
		t.Fatal("running Desktop host did not recover after credential replacement")
	}
}

func TestDesktopBootstrapPairsConfiguredEndpointWithProductRootToken(t *testing.T) {
	tests := map[string]struct {
		configured string
		want       string
	}{
		"default":            {configured: "", want: localruntime.DefaultOrigin},
		"alternate loopback": {configured: "http://127.0.0.1:17172", want: "http://127.0.0.1:17172"},
		"root slash":         {configured: "http://127.0.0.1:17172/", want: "http://127.0.0.1:17172"},
		"https":              {configured: "https://127.0.0.1:17172", want: "https://127.0.0.1:17172"},
		"ipv6 loopback":      {configured: "http://[::1]:17172/", want: "http://[::1]:17172"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "product")
			t.Setenv("HOME", t.TempDir())
			t.Setenv("FLAME_HOME", root)
			t.Setenv("FLAME_LOCAL_RUNTIME_URL", test.configured)
			directory, err := localruntime.DataDirectoryUnder(root)
			if err != nil {
				t.Fatal(err)
			}
			token, err := localruntime.OpenToken(directory.LocalTokenPath())
			if err != nil {
				t.Fatal(err)
			}

			host, err := defaultDesktopHost()
			if err != nil {
				t.Fatal(err)
			}
			bootstrap, err := host.Bootstrap()
			if err != nil {
				t.Fatal(err)
			}
			if bootstrap.LocalRuntime.Endpoint != test.want {
				t.Fatalf("endpoint = %q, want %q", bootstrap.LocalRuntime.Endpoint, test.want)
			}
			if bootstrap.LocalRuntime.LocalToken != token.Value() {
				t.Fatal("Bootstrap did not pair the endpoint with the configured product root token")
			}
		})
	}
}

func TestWindowExitWaitsForTheCurrentDocumentAndRequest(t *testing.T) {
	host := mustDesktopHost(t, t.TempDir())
	resumed := make(chan string, 3)
	if _, held := host.windowExit.hold(func() { resumed <- "startup" }); held {
		t.Fatal("the renderer cannot receive exit requests before it has attached")
	}
	host.GuardWindowExit()
	previous, held := host.windowExit.hold(func() { resumed <- "old page" })
	if !held {
		t.Fatal("renderer was discarded before its plugin cleanup")
	}
	host.windowExit.discard()
	host.GuardWindowExit()
	reload, _ := host.windowExit.hold(func() { resumed <- "reload" })
	quit, held := host.windowExit.hold(func() { resumed <- "quit" })
	if !held {
		t.Fatal("quit proceeded without the current document")
	}
	for _, stale := range []bridge.WindowExitRequest{previous, reload} {
		if err := host.ContinueWindowExit(stale.ID); err == nil {
			t.Fatal("stale permission resumed a different window action")
		}
	}
	if err := host.ContinueWindowExit(quit.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case action := <-resumed:
		if action != "quit" {
			t.Fatalf("resumed %q instead of quit", action)
		}
	case <-t.Context().Done():
		t.Fatal("confirmed exit did not resume")
	}
	if err := host.ContinueWindowExit(quit.ID); err == nil {
		t.Fatal("the same request could close another document")
	}
}
