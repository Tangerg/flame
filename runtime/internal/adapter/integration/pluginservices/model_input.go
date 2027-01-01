package pluginservices

import (
	"context"
	"errors"
	"log/slog"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
)

func (c *CallComposition) ResolveInput(ctx context.Context) ([]plugin.ContributionSource, error) {
	contract, err := pluginsdk.ModelInputContract()
	if err != nil {
		return nil, err
	}
	return plugins.ResolveComposition(ctx, c.calls.installations, c.calls.compositions, contract)
}

func (c *CallComposition) PrepareInput(ctx context.Context, sources []plugin.ContributionSource, selection flamemodel.Selection, request *chat.Request) (*chat.Request, error) {
	if len(sources) == 0 {
		return request, nil
	}
	method, err := pluginsdk.ModelInputMethod()
	if err != nil {
		return nil, err
	}
	current := request
	for _, source := range sources {
		input := pluginsdk.ModelInputRequest{Selection: pluginsdk.ModelSelection{Provider: selection.Provider(), Model: selection.Model(), ReasoningEffort: selection.ReasoningEffort()}, Request: *current}
		result, err := callContribution(ctx, c.calls.backends, source, method, input)
		if err != nil {
			return nil, err
		}
		projected, err := result.Apply(current)
		if err != nil {
			return nil, err
		}
		if projected != current && slog.Default().Enabled(ctx, slog.LevelDebug) {
			before, beforeErr := modeladapter.DescribeRequest(current)
			after, afterErr := modeladapter.DescribeRequest(projected)
			if err := errors.Join(beforeErr, afterErr); err != nil {
				slog.DebugContext(ctx, "model input diagnostics unavailable", telemetry.ContributionID(string(source.Contribution)), telemetry.Error(err))
			} else {
				invocation, _ := framecall.InvocationFrom(ctx)
				slog.DebugContext(ctx, "model input projection change", telemetry.ModelCallID(invocation.ID),
					telemetry.InstallationID(source.Installation), telemetry.ContributionID(string(source.Contribution)),
					telemetry.ScopeRequestProjection(), slog.Any("before.bytes", before.Bytes), slog.Any("after.bytes", after.Bytes),
					slog.Any("messages.first_changed", before.FirstChangedMessage(after)),
					slog.Any("system.changed", before.SystemDigest != after.SystemDigest),
					slog.Any("options.changed", before.OptionsDigest != after.OptionsDigest),
					slog.Any("before.messages.sha256", before.MessagesDigest), slog.Any("after.messages.sha256", after.MessagesDigest))
			}
		}
		current = projected
	}
	return current, nil
}
