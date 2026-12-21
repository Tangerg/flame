package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const RuntimeWatch Name = "runtime.watch"

func registerRuntimeSubscription(registry *Registry) {
	registry.subscription(MethodMeta{Name: RuntimeWatch, GoName: "WatchRuntime", Errors: []protocol.ProblemKind{protocol.ErrTopicInvalid, protocol.ErrPathForbidden}}, (*Handler).WatchRuntime)
}
