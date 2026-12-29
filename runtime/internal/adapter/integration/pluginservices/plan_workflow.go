package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	plancontract "github.com/Tangerg/flame/sdk/go/plugin/planworkflow"
)

func (c *CommandCalls) PlanAuthor(ctx context.Context) (plugin.BindingChoice, error) {
	contract, err := plancontract.Contract()
	if err != nil {
		return plugin.BindingChoice{}, err
	}
	return c.author(ctx, contract)
}

func (c *CommandCalls) PlanAvailable(ctx context.Context) (bool, error) {
	contract, err := plancontract.Contract()
	if err != nil {
		return false, err
	}
	return c.hasAuthor(ctx, contract)
}

func (c *CommandCalls) AuthorPlan(ctx context.Context, author plugin.BindingChoice, proposal planworkflow.Proposal) (_ planworkflow.Document, returned error) {
	contract, err := plancontract.Contract()
	if err != nil {
		return planworkflow.Document{}, err
	}
	location, borrow, err := c.authorSession(ctx, contract, author)
	if err != nil {
		return planworkflow.Document{}, err
	}
	defer func() { returned = errors.Join(returned, borrow.Close()) }()
	method, err := plancontract.AuthorMethod()
	if err != nil {
		return planworkflow.Document{}, err
	}
	decision, err := query(ctx, location, borrow, method, proposal)
	if err != nil {
		return planworkflow.Document{}, err
	}
	return decision.Open()
}
