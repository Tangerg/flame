package pluginservices

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func feedbackSource(source plugin.ContributionSource) extension.AnnotationSource {
	return extension.AnnotationSource{ContributionSource: source.Member(), ContractReference: source.Contract, ContractDigest: source.ContractDigest.String()}
}

func (c *CommandCalls) feedbackProvider(ctx context.Context) (plugins.ContributionBinding, extension.AnnotationSource, bool, error) {
	contract, err := pluginsdk.FeedbackContract()
	if err != nil {
		return plugins.ContributionBinding{}, extension.AnnotationSource{}, false, err
	}
	binding, found, err := plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
	if err != nil || !found {
		return plugins.ContributionBinding{}, extension.AnnotationSource{}, false, err
	}
	return binding, feedbackSource(binding.Source(contract)), true, nil
}

func (c *CommandCalls) FeedbackSource(ctx context.Context) (extension.AnnotationSource, bool, error) {
	_, source, found, err := c.feedbackProvider(ctx)
	return source, found, err
}

func (c *CommandCalls) PrepareFeedback(ctx context.Context, expected extension.AnnotationSource, input extension.FeedbackDraft) (extension.AnnotationSource, framevalue.JSON, error) {
	var zero extension.AnnotationSource
	method, err := pluginsdk.PrepareFeedbackMethod()
	if err != nil {
		return zero, framevalue.JSON{}, err
	}
	route, err := installationCommand(method.Method().Name(), input, func(ctx context.Context) (plugins.ContributionBinding, error) {
		binding, source, found, err := c.feedbackProvider(ctx)
		switch {
		case err != nil:
			return binding, err
		case !found:
			return binding, plugin.ErrUnavailable
		case source != expected:
			return binding, plugin.ErrStale
		}
		return binding, nil
	})
	if err != nil {
		return zero, framevalue.JSON{}, err
	}
	record, payload, err := c.invokeCommand(ctx, route)
	if err != nil {
		return zero, framevalue.JSON{}, err
	}
	return feedbackSource(record.Source), payload, nil
}
