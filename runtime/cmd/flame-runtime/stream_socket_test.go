package main

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"testing"

	"github.com/coder/websocket"
)

func TestShutdownEndsAStreamWaitingForItsReaderBeforeClosingTheSocket(t *testing.T) {
	server := startHTTPServer(t, newRuntimeHTTPConfig(t))
	ctx, cancel := context.WithTimeout(t.Context(), serverShutdownTimeout)
	defer cancel()
	addr, _, err := server.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	conn, _, err := websocket.Dial(ctx, "ws://"+addr.String()+"/rpc/streams", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	// With no credit, even the authentication error waits at its first body byte.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"open","stream":1,"window":0}`)); err != nil {
		t.Fatal(err)
	}
	type control struct {
		Type   string `json:"type"`
		Stream int    `json:"stream"`
		Status int    `json:"status"`
	}
	read := func() control {
		t.Helper()
		kind, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var message control
		if kind != websocket.MessageText || json.Unmarshal(data, &message) != nil {
			t.Fatalf("unexpected stream message %q", data)
		}
		return message
	}
	if got := read(); got != (control{Type: "response", Stream: 1, Status: http.StatusUnauthorized}) {
		t.Fatalf("opening stream: %+v", got)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- server.Shutdown(ctx) }()
	if got := read(); got != (control{Type: "end", Stream: 1}) {
		t.Fatalf("ending stream: %+v", got)
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Fatalf("closing socket: %v", err)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}
