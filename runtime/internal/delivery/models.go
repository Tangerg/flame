package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	modelsList    Name = "models.list"
	ModelsRole    Name = "models.role"
	ModelsSetRole Name = "models.setRole"
)

func registerModels(registry *Registry) {
	registry.query(MethodMeta{Name: modelsList, GoName: "ListModels", Errors: []protocol.ProblemKind{protocol.ErrCatalogUnavailable, protocol.ErrSourceChanged}}, (*Handler).ListModels)
	registry.query(MethodMeta{Name: ModelsRole, GoName: "GetModelRole"}, (*Handler).GetModelRole)
	registry.command[*protocol.RoleModel](MethodMeta{
		Name: ModelsSetRole, GoName: "SetModelRole",
		Errors: []protocol.ProblemKind{protocol.ErrModelUnavailable, protocol.ErrEmbeddingIncompatible},
	}, atomicReplay((*Handler).commitModelRole))
}
