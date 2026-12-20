package testsupport

import (
	"context"
	"testing"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
)

// A scripted model stands in for an installed provider with nothing to
// release.
func OfflineChat(model chat.Model, counter modeladapter.InputTokenCounter, metadata *catalog.Model, pricing accounting.Pricing) (modeladapter.ResolvedChat, error) {
	return modeladapter.NewResolvedChat(model, counter, metadata, pricing,
		func(context.Context) error { return nil },
	)
}

// No usage has a known cost.
func Unpriced() accounting.Pricing { return modeladapter.Pricing("", nil) }

func IsolateProviderEnvironment(t testing.TB) {
	t.Helper()
	t.Setenv("FLAME_PROVIDER", "anthropic")
	t.Setenv("FLAME_MODEL", "claude-opus-5")
	for _, name := range []string{"FLAME_APIKEY", "FLAME_BASEURL", "ANTHROPIC_API_KEY", "FLAME_MCP_SERVERS"} {
		t.Setenv(name, "")
	}
}
