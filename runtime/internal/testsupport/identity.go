package testsupport

import (
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/google/uuid"
)

func InstallationID(t testing.TB) identity.InstallationID {
	t.Helper()
	id, err := identity.ParseInstallation(uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func ServerName(raw string) mcpserver.ServerName {
	return must(mcpserver.ParseServerName(raw))
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

const (
	BuildID                       = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	RuntimeInstanceID             = "runtime_11111111-1111-1111-1111-111111111111"
	IdempotencyNamespace          = "idp_11111111111111111111111111111111"
	AlternateIdempotencyNamespace = "idp_22222222222222222222222222222222"
)
