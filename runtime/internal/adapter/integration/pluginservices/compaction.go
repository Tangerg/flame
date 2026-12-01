package pluginservices

import (
	"context"
	"errors"

	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func (c *CommandCalls) CompactionInstructions(ctx context.Context) (_ string, returned error) {
	contract, err := pluginsdk.CompactionContract()
	if err != nil {
		return "", err
	}
	method, err := pluginsdk.CompactionMethod()
	if err != nil {
		return "", err
	}
	binding, session, err := contributionSession(ctx, c.framework, c.installations, c.selections, c.pool, contract)
	if err != nil {
		return "", err
	}
	defer func() { returned = errors.Join(returned, session.Close()) }()
	instructions, err := query[struct{}, pluginsdk.CompactionInstructions](
		session.Context(), binding, session.Session(), method.Name(), struct{}{}, sdk.ParamsBase{},
	)
	if err != nil {
		return "", err
	}
	if err := instructions.Validate(); err != nil {
		return "", err
	}
	return string(instructions), nil
}
