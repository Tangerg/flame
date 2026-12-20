package delivery

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const RuntimeDescribe Name = "runtime.describe"

func registerLifecycle(registry *Registry) {
	registry.query(MethodMeta{Name: RuntimeDescribe, GoName: "Discover"},
		func(service interface {
			Discover(context.Context) (*protocol.DiscoverResponse, error)
		}, ctx context.Context, _ struct{}) (*protocol.DiscoverResponse, error) {
			return service.Discover(ctx)
		})
}
