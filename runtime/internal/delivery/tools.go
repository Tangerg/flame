package delivery

import "github.com/Tangerg/flame/sdk/go/protocol"

const (
	toolsList    Name = "tools.list"
	toolsInspect Name = "tools.inspect"
)

func registerTools(registry *Registry) {
	registry.query(MethodMeta{Name: toolsList, GoName: "ListTools", Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrWorkspaceUnavailable.Error(), protocol.ErrPathForbidden.Error()}}, (*Handler).ListTools)
	registry.query(MethodMeta{Name: toolsInspect, GoName: "InspectTool", Errors: []string{protocol.ErrWorkspaceUnavailable.Error(), protocol.ErrPathForbidden.Error(), protocol.ErrSourceChanged.Error(), protocol.ErrDiagnosticForbidden.Error()}}, (*Handler).InspectTool)
}
