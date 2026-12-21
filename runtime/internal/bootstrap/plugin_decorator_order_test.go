package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestInstalledModelDecoratorsObserveFrozenBeforeAfterOrder(t *testing.T) {
	binary := fixturePath("call-contributor")
	var mu sync.Mutex
	var order, identities []string
	trace := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var event struct {
			Layer string `json:"layer"`
			Phase string `json:"phase"`
			ID    string `json:"id"`
		}
		if err := json.UnmarshalRead(request.Body, &event); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		order = append(order, event.Layer+":"+event.Phase)
		identities = append(identities, event.ID)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer trace.Close()
	entered, proceed := make(chan struct{}), make(chan struct{})
	finish := sync.OnceFunc(func() { close(proceed) })
	defer finish()
	var calls atomic.Int32
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) > 0 && calls.Add(1) == 1 {
			close(entered)
			select {
			case <-proceed:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return completedTextResponse("decorated result"), nil
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	cfg.maintenance = noMaintenance{}
	r := poMCPOpen(t, cfg)
	defer r.close()
	contract, err := pluginsdk.ModelObserverContract()
	if err != nil {
		t.Fatal(err)
	}
	outer := installCallContributor(t, r, binary, "outer", trace.URL, contract)
	inner := installCallContributor(t, r, binary, "inner", trace.URL, contract)
	first := outer.source("contributor")
	second := inner.source("contributor")
	setOrder := func(members []protocol.Source, key string) {
		t.Helper()
		r.must(delivery.BindingsCompose, r.compose(contract.Config().Reference, members...), key)
	}
	setOrder([]protocol.Source{first, second}, fixtureCommandKey("original-order"))
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "remote order"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	firstRun := r.startText(session.ID, "first", fixtureCommandKey("first"))
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("both installed decorators did not enter the model")
	}
	setOrder([]protocol.Source{second, first}, fixtureCommandKey("next-order"))
	finish()
	awaitBoundary(t, firstRun, "first")
	r.runText(session.ID, "second", fixtureCommandKey("second"))
	mu.Lock()
	defer mu.Unlock()
	want := []string{"outer:before", "inner:before", "inner:after", "outer:after", "inner:before", "outer:before", "outer:after", "inner:after"}
	if !reflect.DeepEqual(order, want) || calls.Load() != 2 {
		t.Fatalf("installed composition order/calls changed: order=%v calls=%d", order, calls.Load())
	}
	for offset := 0; offset < len(identities); offset += 4 {
		if identities[offset] == "" {
			t.Fatal("remote decorators lost model identity")
		}
		for _, id := range identities[offset : offset+4] {
			if id != identities[offset] {
				t.Fatal("nested decorators replaced original identity")
			}
		}
	}
	if identities[0] == identities[4] {
		t.Fatalf("fresh Run reused an earlier model identity: %s", identities[0])
	}
}
