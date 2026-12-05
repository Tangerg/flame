package http_test

import (
	"bytes"
	"context"
	netHTTP "net/http"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runevent"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
)

const testRuntimeInstanceID = testsupport.RuntimeInstanceID

type fakeRuntime struct {
	namespace string
}

func (f *fakeRuntime) Discover(context.Context) (*protocol.DiscoverResponse, error) {
	return &protocol.DiscoverResponse{
		ProtocolVersion: protocol.Version,
		ServerInfo: protocol.ServerInfo{
			Name: "flame-test", Version: "0.0.0", InstanceID: testRuntimeInstanceID,
			DefaultWorkspace: protocol.WorkspaceRef{Path: "/workspace"}, Home: "/home",
		},
		Capabilities: validTestCapabilities(f.namespace),
	}, nil
}

func validTestCapabilities(namespace string) protocol.ServerCapabilities {
	return protocol.ServerCapabilities{
		RunEvents:        []runevent.Kind{},
		RuntimeTopics:    []protocol.RuntimeTopic{},
		StreamingMethods: []string{},
		Features:         map[string]protocol.FeatureCapability{},
		Limits: protocol.RuntimeLimits{
			Idempotency: protocol.IdempotencyLimits{RetentionSeconds: 1, Namespace: namespace},
			RunReplay: protocol.RunReplayLimits{
				Scope: protocol.ReplayScopeRuntimeInstanceRootSegment, MaxEvents: 1, MaxBytes: 1,
			},
			MCPAuthorizationAttempts: protocol.MCPAuthorizationAttemptLimits{RetentionSeconds: 1},
			RuntimeSubscription:      protocol.SubscriptionLimits{MaxTopics: 1, MaxWatches: 1, MaxPaths: 1, MaxDirectoryEntries: 1, MaxFileBytes: 1},
		},
	}
}

func newTestEndpoint(t *testing.T) *delivery.Endpoint {
	t.Helper()
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: t.TempDir(), ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	})
	endpoint, err := delivery.NewEndpoint(&fakeRuntime{namespace: stores.Idempotency.Namespace().String()}, delivery.EndpointConfig{
		Lifetime: t.Context(), IdempotencyStore: stores.Idempotency, ValidateStorage: stores.ValidateDirectory,
	})
	if err != nil {
		t.Fatal(err)
	}
	return endpoint
}

func readBody(r *netHTTP.Response) string {
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(r.Body)
	return buf.String()
}
