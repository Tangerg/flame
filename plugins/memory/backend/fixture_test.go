package main

import (
	"context"
	"errors"
	"sync"
	"testing"

	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/sqlite"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
)

type memoryBackend struct {
	store     *sqlite.AgentMemoryStore
	exports   map[string]frame.Service
	contracts rpc.Contracts
	close     func()
}

// openMemoryBackend prepares the production unit in this process, without a host.
func openMemoryBackend(t *testing.T, path string) memoryBackend {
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
	prepared, err := unit.Open(t.Context(), backend.Setup{Lifetime: lifetime})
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

// callMemory queries when id is empty and otherwise issues command id.
func callMemory[P, R any](ctx context.Context, b memoryBackend, method frame.TypedMethod[P, R], id string, input P) (R, error) {
	if id == "" {
		return method.Query(ctx, b.exports[operationsContribution], input)
	}
	return method.Command(ctx, b.exports[operationsContribution], id, input)
}
