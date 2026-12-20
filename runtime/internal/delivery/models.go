package delivery

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	modelsList    Name = "models.list"
	ModelsRole    Name = "models.role"
	ModelsSetRole Name = "models.setRole"
)

func registerModels(registry *Registry) {
	registry.query(MethodMeta{Name: modelsList, GoName: "ListModels", Errors: pluginProviderErrors(protocol.ErrProviderError.Error())}, (*Handler).ListModels)
	registry.query(MethodMeta{Name: ModelsRole, GoName: "GetModelRole"}, (*Handler).GetModelRole)
	registry.requiredReplayCommand(MethodMeta{
		Name: ModelsSetRole, GoName: "SetModelRole", Result: reflect.TypeFor[*protocol.RoleModel](),
		Errors: pluginProviderErrors(protocol.ErrRevisionConflict.Error(), protocol.ErrModelUnavailable.Error()),
	}, atomicReplay((*Handler).commitModelRole))
}
