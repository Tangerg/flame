package delivery

import "github.com/Tangerg/flame/sdk/go/protocol"

const (
	toolsList    Name = "tools.list"
	toolsInspect Name = "tools.inspect"
)

func registerTools(registry *Registry) {
	registry.query(MethodMeta{Name: toolsList, GoName: "ListTools", Errors: []error{protocol.ErrNotFound}}, (*Handler).ListTools)
	registry.query(MethodMeta{Name: toolsInspect, GoName: "InspectTool", Errors: []error{protocol.ErrWorkspaceUnavailable, protocol.ErrPathForbidden, protocol.ErrSourceChanged, protocol.ErrDiagnosticForbidden}}, (*Handler).InspectTool)
}
