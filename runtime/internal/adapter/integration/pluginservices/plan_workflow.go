package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	planmcp "github.com/Tangerg/flame/sdk/go/plugin/planworkflow"
)

func (c *CommandCalls) PlanAuthor(ctx context.Context) (plugin.BindingChoice, bool, error) {
	contract, err := planmcp.Contract()
	if err != nil {
		return plugin.BindingChoice{}, false, err
	}
	return c.selectedAuthor(ctx, contract)
}

func (c *CommandCalls) PlanAvailable(ctx context.Context) (bool, error) {
	_, found, err := c.PlanAuthor(ctx)
	return found, err
}

func (c *CommandCalls) AuthorPlan(ctx context.Context, author plugin.BindingChoice, proposal planworkflow.Proposal) (_ planworkflow.Document, returned error) {
	contract, err := planmcp.Contract()
	if err != nil {
		return planworkflow.Document{}, err
	}
	location, borrow, err := c.authorSession(ctx, contract, author)
	if err != nil {
		return planworkflow.Document{}, err
	}
	defer func() { returned = errors.Join(returned, borrow.Close()) }()
	method, err := planmcp.AuthorMethod()
	if err != nil {
		return planworkflow.Document{}, err
	}
	decision, err := query(ctx, location, borrow, method, proposal)
	if err != nil {
		return planworkflow.Document{}, err
	}
	return decision.Open()
}

func (c *CommandCalls) ReviewPlan(ctx context.Context, author plugin.BindingChoice, document planworkflow.Document) (_ string, returned error) {
	contract, err := planmcp.Contract()
	if err != nil {
		return "", err
	}
	location, borrow, err := c.authorSession(ctx, contract, author)
	if err != nil {
		return "", err
	}
	defer func() { returned = errors.Join(returned, borrow.Close()) }()
	method, err := planmcp.ReviewMethod()
	if err != nil {
		return "", err
	}
	return query(ctx, location, borrow, method, document)
}
