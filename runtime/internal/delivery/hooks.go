package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	hooksList     Name = "hooks.list"
	hooksSetTrust Name = "hooks.setTrust"
)

func registerHooks(registry *Registry) {
	registry.query(MethodMeta{Name: hooksList, GoName: "ListHooks", Errors: []protocol.ProblemKind{protocol.ErrWorkspaceUnavailable, protocol.ErrHooksInvalid}}, (*handler).ListHooks)
	registry.command[*protocol.Hooks](MethodMeta{Name: hooksSetTrust, GoName: "SetHookTrust", Errors: []protocol.ProblemKind{protocol.ErrWorkspaceChanged, protocol.ErrLaunchForbidden, protocol.ErrHooksInvalid}}, atomicReplay((*handler).commitHookTrust))
}
