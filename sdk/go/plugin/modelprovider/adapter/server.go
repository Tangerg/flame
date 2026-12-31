package adapter

import (
	"context"
	"errors"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	frame "github.com/Tangerg/frame/sdk/go"
)

const Contribution = "model-provider"

func (c Catalog) Unit() (backend.Unit, error) {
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
			return c.published(request.Providers), nil
		})),
		implement(remote.ImplementQuery(c.remoteModels)),
		implement(verify.ImplementQuery(c.verify)),
		implement(stream.ImplementCommand(c.stream)),
		implement(count.ImplementQuery(c.count)),
		implement(embed.ImplementCommand(c.embed)),
	}
	if err := errors.Join(errs...); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{Contribution: contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{Contribution: implementations}}, nil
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

func (c Catalog) remoteModels(ctx context.Context, connection modelprovider.Connection) ([]string, error) {
	definition, client, err := c.client(connection)
	if err != nil {
		return nil, invalidConnection()
	}
	values, err := definition.listModels(ctx, client)
	if err != nil {
		return nil, &frame.Refusal{Code: string(failure(err).Kind), Message: "model provider: model discovery failed"}
	}
	return values, nil
}

func (c Catalog) verify(ctx context.Context, connection modelprovider.Connection) (struct{}, error) {
	definition, client, err := c.client(connection)
	if errors.Is(err, errWrongKeyType) {
		return struct{}{}, &frame.Refusal{Code: string(modelprovider.InvalidCredentials), Message: errWrongKeyType.Error()}
	}
	if err != nil {
		return struct{}{}, invalidConnection()
	}
	if definition.Verify == nil {
		return struct{}{}, &frame.Refusal{Code: string(modelprovider.VerificationUnsupported), Message: "model provider: connection verification unavailable"}
	}
	if err := definition.Verify(ctx, client); err != nil {
		code := string(failure(err).Kind)
		if reason, ok := errors.AsType[modelprovider.VerificationError](err); ok {
			switch reason {
			case modelprovider.VerificationUnsupported, modelprovider.CredentialRejected, modelprovider.NotEntitled, modelprovider.QuotaExhausted:
				code = string(reason)
			}
		}
		return struct{}{}, &frame.Refusal{Code: code, Message: "model provider: connection verification failed"}
	}
	return struct{}{}, nil
}

func invalidConnection() error {
	return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: "model provider: invalid connection"}
}
