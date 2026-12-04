package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (c *CommandCalls) PrepareFeedback(ctx context.Context, input extension.FeedbackDraft) (extension.AnnotationSource, framevalue.JSON, error) {
	contract, err := pluginsdk.FeedbackContract()
	if err != nil {
		return extension.AnnotationSource{}, framevalue.JSON{}, err
	}
	method, err := pluginsdk.PrepareFeedbackMethod()
	if err != nil {
		return extension.AnnotationSource{}, framevalue.JSON{}, err
	}
	reply, err := invokeResolvedCommand(ctx, c, method.Name(), input, framevalue.JSON.Validate, func(ctx context.Context) (plugins.ContributionBinding, error) {
		binding, found, err := plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
		if err != nil {
			return binding, err
		}
		if !found {
			return binding, plugin.ErrUnavailable
		}
		if expected := input.Source; expected != nil && (binding.InstallationID.String() != expected.InstallationID || binding.Digest.String() != expected.Release || binding.ContributionID.String() != expected.Contribution) {
			return binding, plugin.ErrStale
		}
		return binding, nil
	}, nil)
	if err != nil {
		if _, refused := errors.AsType[*framecall.Refusal](err); refused && !errors.Is(err, plugin.ErrCommandUnconfirmed) {
			err = errors.Join(plugin.ErrInvalid, err)
		}
		return extension.AnnotationSource{}, framevalue.JSON{}, err
	}
	source := extension.AnnotationSource{ContributionSource: extension.ContributionSource{InstallationID: reply.binding.InstallationID.String(), Release: reply.binding.Digest.String(), Contribution: reply.binding.ContributionID.String()}, ContractReference: contract.Descriptor().Reference}
	return source, reply.value, nil
}
