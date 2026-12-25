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

func (c *CommandCalls) FeedbackSource(ctx context.Context) (extension.AnnotationSource, bool, error) {
	contract, err := pluginsdk.FeedbackContract()
	if err != nil {
		return extension.AnnotationSource{}, false, err
	}
	resolved, err := c.role(ctx, contract)
	if err != nil || resolved.Availability != plugin.Available {
		return extension.AnnotationSource{}, false, err
	}
	return feedbackSource(resolved.Binding.Source(contract)), true, nil
}

func (c *CommandCalls) PrepareFeedback(ctx context.Context, expected extension.AnnotationSource, input extension.FeedbackDraft) (extension.AnnotationSource, framevalue.JSON, error) {
	var zero extension.AnnotationSource
	contract, err := pluginsdk.FeedbackContract()
	if err != nil {
		return zero, framevalue.JSON{}, err
	}
	method, err := pluginsdk.PrepareFeedbackMethod()
	if err != nil {
		return zero, framevalue.JSON{}, err
	}
	route, err := installationCommand(method.Method().Name(), input, func(ctx context.Context) (plugins.ContributionBinding, error) {
		binding, err := c.required(ctx, contract)
		if err == nil && feedbackSource(binding.Source(contract)) != expected {
			err = plugin.ErrStale
		}
		return binding, err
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
