package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	providersList   Name = "providers.list"
	ProvidersUpdate Name = "providers.update"
	providersTest   Name = "providers.test"
)

func registerProviders(registry *Registry) {
	registry.query(MethodMeta{Name: providersList, GoName: "ListProviders"}, (*handler).ListProviders)
	registry.command[*protocol.Provider](MethodMeta{Name: ProvidersUpdate, GoName: "UpdateProvider", Errors: []protocol.ProblemKind{protocol.ErrEndpointForbidden, protocol.ErrSecretInvalid, protocol.ErrSourceChanged}}, atomicReplay((*handler).commitProviderUpdate))

	registerExternalCommand(registry, MethodMeta{Name: providersTest, GoName: "TestProvider", Errors: []protocol.ProblemKind{protocol.ErrEndpointForbidden, protocol.ErrSecretInvalid, protocol.ErrSourceChanged}}, (*handler).testProvider)
}
