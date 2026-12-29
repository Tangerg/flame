package main

import (
	"context"
	"testing"

	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/backendtest"
	frame "github.com/Tangerg/frame/sdk/go"
)

type memoryBackend struct {
	exports   map[string]frame.Service
	contracts rpc.Contracts
	close     func()
}

// openMemoryBackend prepares the production unit in this process, without a host.
func openMemoryBackend(t *testing.T, data string) memoryBackend {
	t.Helper()
	unit, err := newUnit(data)
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	setup, closeBackend := backendtest.NewSetup(t)
	prepared, err := unit.Open(t.Context(), setup)
	if err != nil {
		t.Fatal(err)
	}
	return memoryBackend{exports: prepared.Exports, contracts: contracts, close: closeBackend}
}

// callMemory queries when id is empty and otherwise issues command id.
func callMemory[P, R any](ctx context.Context, b memoryBackend, method frame.TypedMethod[P, R], id string, input P) (R, error) {
	if id == "" {
		return method.Query(ctx, b.exports[operationsContribution], input)
	}
	return method.Command(ctx, b.exports[operationsContribution], id, input)
}
