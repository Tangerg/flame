package testsupport

import (
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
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

func ServerName(raw string) mcpserver.Name { return Must(mcpserver.ParseName(raw)) }

func MustModelSelection(provider, model string) flamemodel.Selection {
	return Must(flamemodel.New(provider, model))
}

func MustSessionID(text string) identity.SessionID      { return Must(identity.ParseSession(text)) }
func MustRunID(text string) identity.RunID              { return Must(identity.ParseRun(text)) }
func MustSegmentID(text string) identity.SegmentID      { return Must(identity.ParseSegment(text)) }
func MustItemID(text string) identity.ItemID            { return Must(identity.ParseItem(text)) }
func MustIncarnation(text string) goalref.IncarnationID { return Must(goalref.ParseIncarnation(text)) }

func Must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

const (
	BuildID                       = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	RuntimeInstanceID             = "runtime_11111111-1111-1111-1111-111111111111"
	AlternateIdempotencyNamespace = "idp_22222222222222222222222222222222"
)
