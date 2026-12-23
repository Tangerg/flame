package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	goalmcp "github.com/Tangerg/flame/sdk/go/plugin/goalworkflow"
)

func (c *CommandCalls) GoalAuthor(ctx context.Context) (plugin.BindingChoice, bool, error) {
	contract, err := goalmcp.Contract()
	if err != nil {
		return plugin.BindingChoice{}, false, err
	}
	return c.selectedAuthor(ctx, contract)
}

func (c *CommandCalls) GoalAvailable(ctx context.Context) (bool, error) {
	_, found, err := c.GoalAuthor(ctx)
	return found, err
}

func (c *CommandCalls) DecideGoal(ctx context.Context, author plugin.BindingChoice, input goalworkflow.Request) (_ goalworkflow.Decision, returned error) {
	contract, err := goalmcp.Contract()
	if err != nil {
		return goalworkflow.Decision{}, err
	}
	location, borrow, err := c.authorSession(ctx, contract, author)
	if err != nil {
		return goalworkflow.Decision{}, err
	}
	defer func() { returned = errors.Join(returned, borrow.Close()) }()
	method, err := goalmcp.DecideMethod()
	if err != nil {
		return goalworkflow.Decision{}, err
	}
	return query(ctx, location, borrow, method, input)
}
