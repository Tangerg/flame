package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	goalcontract "github.com/Tangerg/flame/sdk/go/plugin/goalworkflow"
)

func (c *CommandCalls) GoalAuthor(ctx context.Context) (plugin.BindingChoice, error) {
	contract, err := goalcontract.Contract()
	if err != nil {
		return plugin.BindingChoice{}, err
	}
	return c.author(ctx, contract)
}

func (c *CommandCalls) GoalAvailable(ctx context.Context) (bool, error) {
	contract, err := goalcontract.Contract()
	if err != nil {
		return false, err
	}
	return c.hasAuthor(ctx, contract)
}

func (c *CommandCalls) DecideGoal(ctx context.Context, author plugin.BindingChoice, input goalworkflow.Request) (_ goalworkflow.Decision, returned error) {
	contract, err := goalcontract.Contract()
	if err != nil {
		return goalworkflow.Decision{}, err
	}
	location, borrow, err := c.authorSession(ctx, contract, author)
	if err != nil {
		return goalworkflow.Decision{}, err
	}
	defer func() { returned = errors.Join(returned, borrow.Close()) }()
	method, err := goalcontract.DecideMethod()
	if err != nil {
		return goalworkflow.Decision{}, err
	}
	return query(ctx, location, borrow, method, input)
}
