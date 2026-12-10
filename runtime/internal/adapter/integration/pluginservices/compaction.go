package pluginservices

import (
	"context"
	"errors"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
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
	binding, session, err := contributionSession(ctx, c.framework, c.installations, c.selections, c.backends, contract)
	if err != nil {
		return "", err
	}
	defer func() { returned = errors.Join(returned, session.Close()) }()
	instructions, err := query[struct{}, pluginsdk.CompactionInstructions](
		ctx, binding, session, method.Method().Name(), struct{}{})
	if err != nil {
		return "", err
	}
	if err := instructions.Validate(); err != nil {
		return "", err
	}
	return string(instructions), nil
}
