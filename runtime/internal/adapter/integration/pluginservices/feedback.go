package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func feedbackSource(binding plugins.ContributionBinding) extension.AnnotationSource {
	return extension.AnnotationSource{ContributionSource: binding.ContributionSource(), ContractReference: pluginsdk.FeedbackReference, ContractDigest: binding.Contract.Digest().String()}
}

func (c *CommandCalls) FeedbackSource(ctx context.Context) (extension.AnnotationSource, bool, error) {
	contract, err := pluginsdk.FeedbackContract()
	if err != nil {
		return extension.AnnotationSource{}, false, err
	}
	binding, found, err := plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
	if err != nil || !found {
		return extension.AnnotationSource{}, false, err
	}
	return feedbackSource(binding), true, nil
}

func (c *CommandCalls) PrepareFeedback(ctx context.Context, expected extension.AnnotationSource, input extension.FeedbackDraft) (extension.AnnotationSource, framevalue.JSON, error) {
	contract, err := pluginsdk.FeedbackContract()
	if err != nil {
		return extension.AnnotationSource{}, framevalue.JSON{}, err
	}
	method, err := pluginsdk.PrepareFeedbackMethod()
	if err != nil {
		return extension.AnnotationSource{}, framevalue.JSON{}, err
	}
	reply, err := invokeResolvedCommand(ctx, c, method.Method().Name(), input, framevalue.JSON.Validate, func(ctx context.Context) (plugins.ContributionBinding, error) {
		binding, found, err := plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
		if err != nil {
			return binding, err
		}
		if !found {
			return binding, plugin.ErrUnavailable
		}
		if feedbackSource(binding) != expected {
			return binding, plugin.ErrStale
		}
		return binding, nil
	})
	if err != nil {
		if _, refused := frame.RefusalOf(err); refused {
			err = errors.Join(plugin.ErrInvalid, err)
		}
		return extension.AnnotationSource{}, framevalue.JSON{}, err
	}
	source := feedbackSource(reply.binding)
	return source, reply.value, nil
}
