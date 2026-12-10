package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/codeintel"
	frame "github.com/Tangerg/frame/sdk/go"
)

func (c *CommandCalls) AcquireCodeIntelligence(ctx context.Context) (toolset.CodeIntelligenceUse, bool, error) {
	contract, err := codeintel.Contract()
	if err != nil {
		return nil, false, err
	}
	_, selected, err := c.selections.Get(ctx, contract.Config().Reference)
	if err != nil || !selected {
		return nil, false, err
	}
	binding, borrowed, err := contributionSession(ctx, c.framework, c.installations, c.selections, c.backends, contract)
	if errors.Is(err, errInactive) {
		return nil, false, plugin.ErrUnavailable
	}
	if err != nil {
		return nil, false, err
	}
	return &codeIntelligenceUse{ctx: ctx, binding: binding, session: borrowed}, true, nil
}

// codeIntelligenceUse serves one acquisition's calls under its caller's context.
type codeIntelligenceUse struct {
	ctx     context.Context
	binding plugins.ContributionBinding
	session *backend.Lease
}

func (u *codeIntelligenceUse) Format(document codeintel.Document) (codeintel.Transformation, error) {
	if err := document.Validate(); err != nil {
		return codeintel.Transformation{}, err
	}
	method, err := codeintel.FormatMethod()
	if err != nil {
		return codeintel.Transformation{}, err
	}
	result, err := query[codeintel.Document, codeintel.Transformation](u.ctx, u.binding, u.session, method.Method().Name(), document)
	if err == nil {
		err = result.Validate(document)
	}
	return result, errors.Join(err, frame.ContextError(u.ctx))
}

func (u *codeIntelligenceUse) Inspect(input codeintel.Inspection) (codeintel.Report, error) {
	if err := input.Validate(); err != nil {
		return codeintel.Report{}, err
	}
	method, err := codeintel.InspectMethod()
	if err != nil {
		return codeintel.Report{}, err
	}
	result, err := query[codeintel.Inspection, codeintel.Report](u.ctx, u.binding, u.session, method.Method().Name(), input)
	if err == nil {
		err = result.Validate(input.Document)
	}
	return result, errors.Join(err, frame.ContextError(u.ctx))
}

func (u *codeIntelligenceUse) Close() error { return u.session.Close() }
