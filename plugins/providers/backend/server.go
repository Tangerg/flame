package main

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
)

const contribution = "model-provider"

func newUnit(endpoints gateway) (backend.Unit, error) {
	contract, err := modelprovider.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	var errs []error
	profiles := lookupMethod(modelprovider.ProfilesMethod, &errs)
	remote := lookupMethod(modelprovider.RemoteModelsMethod, &errs)
	verify := lookupMethod(modelprovider.VerifyMethod, &errs)
	stream := lookupMethod(modelprovider.StreamMethod, &errs)
	count := lookupMethod(modelprovider.CountMethod, &errs)
	embed := lookupMethod(modelprovider.EmbedMethod, &errs)
	if err := errors.Join(errs...); err != nil {
		return backend.Unit{}, err
	}
	implement := func(implementation frame.Implementation, err error) frame.Implementation {
		errs = append(errs, err)
		return implementation
	}
	implementations := []frame.Implementation{
		implement(profiles.ImplementQuery(func(_ context.Context, request modelprovider.ProfilesRequest) ([]modelprovider.Profile, error) {
			return providers.published(request.Providers), nil
		})),
		implement(remote.ImplementQuery(endpoints.remoteModels)),
		implement(verify.ImplementQuery(endpoints.verify)),
		implement(stream.ImplementCommand(endpoints.stream)),
		implement(count.ImplementQuery(endpoints.count)),
		implement(embed.ImplementCommand(endpoints.embed)),
	}
	if err := errors.Join(errs...); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contribution: contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{contribution: implementations}}, nil
		},
	}, nil
}

func lookupMethod[M any](resolve func() (M, error), errs *[]error) M {
	method, err := resolve()
	if err != nil {
		*errs = append(*errs, err)
	}
	return method
}
