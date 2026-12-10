package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	planmcp "github.com/Tangerg/flame/sdk/go/plugin/planworkflow"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
)

func (c *CommandCalls) PlanAvailable(ctx context.Context) (bool, error) {
	contract, err := planmcp.Contract()
	if err != nil {
		return false, err
	}
	_, found, err := plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
	return found, err
}

func (c *CommandCalls) AuthorPlan(ctx context.Context, source extension.ContributionSource, proposal planworkflow.Proposal) (_ planworkflow.AuthoredDocument, returned error) {
	contract, err := planmcp.Contract()
	if err != nil {
		return planworkflow.AuthoredDocument{}, err
	}
	location, borrow, err := workflowSession(ctx, c, contract, source)
	if err != nil {
		return planworkflow.AuthoredDocument{}, err
	}
	defer func() { returned = errors.Join(returned, borrow.Close()) }()
	method, err := planmcp.AuthorMethod()
	if err != nil {
		return planworkflow.AuthoredDocument{}, err
	}
	decision, err := query[planworkflow.Proposal, planworkflow.Decision](ctx, location, borrow, method.Method().Name(), proposal)
	if err != nil {
		return planworkflow.AuthoredDocument{}, err
	}
	document, err := decision.Open()
	return planworkflow.AuthoredDocument{Document: document, Source: location.ContributionSource()}, err
}

func (c *CommandCalls) ReviewPlan(ctx context.Context, source extension.ContributionSource, document planworkflow.Document) (_ string, returned error) {
	contract, err := planmcp.Contract()
	if err != nil {
		return "", err
	}
	location, borrow, err := workflowSession(ctx, c, contract, source)
	if err != nil {
		return "", err
	}
	defer func() { returned = errors.Join(returned, borrow.Close()) }()
	method, err := planmcp.ReviewMethod()
	if err != nil {
		return "", err
	}
	text, err := query[planworkflow.Document, string](ctx, location, borrow, method.Method().Name(), document)
	return text, err
}
