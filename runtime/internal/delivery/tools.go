package delivery

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	ToolsList       Name = "tools.list"
	ToolsSetEnabled Name = "tools.setEnabled"
	toolsInspect    Name = "tools.inspect"
)

func registerTools(registry *Registry) {
	registry.query(MethodMeta{Name: ToolsList, GoName: "ListTools", Errors: []protocol.ProblemKind{protocol.ErrNotFound}}, (*Handler).ListTools)
	registry.command(MethodMeta{Name: ToolsSetEnabled, GoName: "SetToolEnabled", Errors: []protocol.ProblemKind{protocol.ErrSourceChanged}, Result: reflect.TypeFor[*protocol.ToolSwitch]()}, atomicReplay((*Handler).commitToolSwitch))
	registry.query(MethodMeta{Name: toolsInspect, GoName: "InspectTool", Errors: []protocol.ProblemKind{protocol.ErrWorkspaceUnavailable, protocol.ErrPathForbidden, protocol.ErrSourceChanged, protocol.ErrDiagnosticForbidden}}, (*Handler).InspectTool)
}
