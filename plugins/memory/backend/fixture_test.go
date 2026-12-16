package main

import (
	"context"
	"errors"
	"sync"
	"testing"

	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/sqlite"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

type memoryBackend struct {
	store     *sqlite.AgentMemoryStore
	exports   map[string]frame.Service
	contracts rpc.Contracts
	close     func()
}

// openMemoryBackend prepares the production unit in this process. model answers
// the backend's host model calls; nil leaves the backend without a host.
func openMemoryBackend(t *testing.T, path string, model chat.Model) memoryBackend {
	t.Helper()
	db, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewAgentMemoryStore(db)
	unit, err := newUnit(db, store, filesystem.DirectoryResolver{})
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	lifetime := frame.NewLifetime(t.Context())
	setup := backend.Setup{Lifetime: lifetime}
	if model != nil {
		setup.Host = modelHost(t, model)
	}
	prepared, err := unit.Open(t.Context(), setup)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	closeBackend := func() {
		once.Do(func() {
			_, closeErr := lifetime.Close(context.Background())
			if err := errors.Join(closeErr, db.Close()); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(closeBackend)
	return memoryBackend{store: store, exports: prepared.Exports, contracts: contracts, close: closeBackend}
}

func modelHost(t *testing.T, model chat.Model) frame.Service {
	t.Helper()
	method, err := pluginsdk.ModelMethod()
	if err != nil {
		t.Fatal(err)
	}
	contract, err := frame.NewCapability(backend.HostReference, method.Method())
	if err != nil {
		t.Fatal(err)
	}
	implementation, err := pluginsdk.ModelCallImplementation(func(ctx context.Context, _ string, request chat.Request) (*chat.Response, error) {
		return model.Call(ctx, &request)
	})
	if err != nil {
		t.Fatal(err)
	}
	host, err := frame.Implement(contract, implementation)
	if err != nil {
		t.Fatal(err)
	}
	return host
}

// callMemory queries when id is empty and otherwise issues command id.
func callMemory[P, R any](ctx context.Context, b memoryBackend, method frame.TypedMethod[P, R], id string, input P) (R, error) {
	if id == "" {
		return method.Query(ctx, b.exports[contribution], input)
	}
	return method.Command(ctx, b.exports[contribution], id, input)
}

func memoryReceipt[P, R any](ctx context.Context, b memoryBackend, method frame.TypedMethod[P, R], id string, input P) (R, bool, error) {
	var zero R
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return zero, false, err
	}
	read, err := pluginsdk.ReceiptMethod()
	if err != nil {
		return zero, false, err
	}
	receipt, err := read.Query(ctx, b.exports[backend.ReceiptsExport], pluginsdk.ReceiptRequest{ID: pluginsdk.CommandID(id), Method: method.Method().Name(), InputDigest: admitted.Digest()})
	if err != nil || !receipt.HasReply() {
		return zero, receipt.HasReply(), err
	}
	value, err := pluginsdk.DecodeReply[R](receipt.Reply)
	return value, true, err
}
