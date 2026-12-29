package main

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func openTestStore(t *testing.T, directory string) *store {
	t.Helper()
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := openStore(t.Context(), filepath.Join(directory, "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

// observedCall is one call frame Runtime sent the backend.
type observedCall struct {
	Method string `json:"method"`
	Params struct {
		Member    string         `json:"member"`
		CommandID string         `json:"commandID"`
		Input     jsontext.Value `json:"input"`
	} `json:"params"`
}

func (c observedCall) toolName() string {
	var call struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(c.Params.Input, &call)
	return call.Name
}

// serveObserved serves unit to every backend process the Runtime under test
// starts through its relay, and lets observe act on each call before the
// backend reads it. It prints the address the Runtime test relays to and
// returns a function that stops serving.
func serveObserved(t *testing.T, unit backend.Unit, observe func(context.Context, observedCall) error) func() {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var served sync.WaitGroup
	served.Go(func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			served.Go(func() { serveObservedConnection(t.Context(), connection, unit, observe) })
		}
	})
	fmt.Println(listener.Addr().String())
	return sync.OnceFunc(func() {
		_ = listener.Close()
		served.Wait()
	})
}

func serveObservedConnection(ctx context.Context, connection net.Conn, unit backend.Unit, observe func(context.Context, observedCall) error) {
	received, relay := io.Pipe()
	go func() {
		lines := bufio.NewReader(connection)
		for {
			line, err := lines.ReadBytes('\n')
			if len(line) > 0 {
				var call observedCall
				if json.Unmarshal(line, &call) == nil && call.Method == "call" {
					if err := observe(ctx, call); err != nil {
						relay.CloseWithError(err)
						return
					}
				}
				if _, err := relay.Write(line); err != nil {
					return
				}
			}
			if err != nil {
				relay.CloseWithError(err)
				return
			}
		}
	}()
	_ = backend.ServeChannel(ctx, observedChannel{Reader: received, Conn: connection}, unit)
}

type observedChannel struct {
	io.Reader
	net.Conn
}

func (c observedChannel) Read(p []byte) (int, error) { return c.Reader.Read(p) }
