package delivery

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	providersList   Name = "providers.list"
	ProvidersUpdate Name = "providers.update"
	providersTest   Name = "providers.test"
)

func registerProviders(registry *Registry) {
	registry.query(MethodMeta{Name: providersList, GoName: "ListProviders"}, (*Handler).ListProviders)
	registry.command(MethodMeta{Name: ProvidersUpdate, GoName: "UpdateProvider", Errors: []protocol.ProblemKind{protocol.ErrCatalogUnavailable, protocol.ErrEndpointForbidden, protocol.ErrSecretInvalid, protocol.ErrSourceChanged}, Result: reflect.TypeFor[*protocol.Provider]()}, atomicReplay((*Handler).commitProviderUpdate))

	registerExternalCommand(registry, MethodMeta{Name: providersTest, GoName: "TestProvider", Errors: []protocol.ProblemKind{protocol.ErrCatalogUnavailable, protocol.ErrEndpointForbidden, protocol.ErrSecretInvalid, protocol.ErrTestForbidden, protocol.ErrSourceChanged}}, (*Handler).testProvider)
}
