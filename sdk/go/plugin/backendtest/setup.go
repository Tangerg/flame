// Package backendtest runs plugin backends in tests without starting a process.
package backendtest

import (
	"context"
	"testing"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	frame "github.com/Tangerg/frame/sdk/go"
)

// NewSetup gives an isolated activation its own lifetime. The test waits for
// cleanup on exit. Call stop earlier to reopen the same data after a restart.
func NewSetup(t testing.TB) (setup backend.Setup, stop func()) {
	t.Helper()
	lifetime := frame.NewLifetime(t.Context())
	stop = func() {
		t.Helper()
		if _, err := lifetime.Close(context.Background()); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(stop)
	return backend.Setup{Lifetime: lifetime}, stop
}
