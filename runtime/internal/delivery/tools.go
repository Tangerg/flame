package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	ToolsList       Name = "tools.list"
	ToolsSetEnabled Name = "tools.setEnabled"
	toolsInspect    Name = "tools.inspect"
)

func registerTools(registry *Registry) {
	registry.query(MethodMeta{Name: ToolsList, GoName: "ListTools", Errors: []protocol.ProblemKind{protocol.ErrNotFound}}, (*handler).ListTools)
	registry.command[*protocol.ToolSwitch](MethodMeta{Name: ToolsSetEnabled, GoName: "SetToolEnabled", Errors: []protocol.ProblemKind{protocol.ErrSourceChanged}}, atomicReplay((*handler).commitToolSwitch))
	registry.query(MethodMeta{Name: toolsInspect, GoName: "InspectTool", Errors: []protocol.ProblemKind{protocol.ErrWorkspaceUnavailable, protocol.ErrPathForbidden, protocol.ErrSourceChanged, protocol.ErrDiagnosticForbidden}}, (*handler).InspectTool)
}
