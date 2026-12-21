package delivery

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	hooksList     Name = "hooks.list"
	hooksSetTrust Name = "hooks.setTrust"
)

func registerHooks(registry *Registry) {
	registry.query(MethodMeta{Name: hooksList, GoName: "ListHooks", Errors: []protocol.ProblemKind{protocol.ErrWorkspaceUnavailable}}, (*Handler).ListHooks)
	registry.command(MethodMeta{Name: hooksSetTrust, GoName: "SetHookTrust", Result: reflect.TypeFor[*protocol.Hooks](), Errors: []protocol.ProblemKind{protocol.ErrWorkspaceChanged, protocol.ErrLaunchForbidden}}, atomicReplay((*Handler).commitHookTrust))
}
