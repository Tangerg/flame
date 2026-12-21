package delivery

import "github.com/Tangerg/flame/sdk/go/protocol"

const guidanceList Name = "guidance.list"

func registerGuidance(registry *Registry) {
	registry.query(MethodMeta{Name: guidanceList, GoName: "ListGuidance", Errors: []protocol.ProblemKind{protocol.ErrPathForbidden, protocol.ErrNotFound, protocol.ErrPromptSourceTooLarge}}, (*Handler).ListGuidance)
}
