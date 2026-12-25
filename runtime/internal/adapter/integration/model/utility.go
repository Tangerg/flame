package model

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/telemetry"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// UtilityWriter writes the text Runtime's own background work needs.
type UtilityWriter struct{ client chatclient.Client }

func NewUtilityWriter(model chat.Model) (*UtilityWriter, error) {
	client, err := chatclient.New(model)
	if err != nil {
		return nil, err
	}
	return &UtilityWriter{client: client}, nil
}

type UtilityTask string

const (
	CompactionTask UtilityTask = "compaction"
	AutoReviewTask UtilityTask = "auto_review"
)

type UtilityPrompt struct {
	Task            UtilityTask
	Instructions    string
	Input           string
	MaxOutputTokens int64
}

func (w *UtilityWriter) Write(ctx context.Context, prompt UtilityPrompt) (text string, err error) {
	// Request, usage and finish-reason telemetry belong to Scope's model span, so this
	// span records only the product operation and the input it spent.
	ctx, span := otel.Tracer("github.com/Tangerg/flame/runtime/internal/adapter/integration/model").Start(ctx, "utility model",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("utility.task", string(prompt.Task)),
			attribute.Int("utility.input_bytes", len(prompt.Instructions)+len(prompt.Input)),
		),
	)
	defer func() {
		recordUtilityFailure(span, err)
		span.End()
	}()
	text, err = w.client.Output(ctx, &chat.Request{Messages: []chat.Message{
		chat.NewSystemMessage(prompt.Instructions),
		chat.NewUserMessage(chat.NewTextPart(prompt.Input)),
	}, Options: chat.Options{MaxOutputTokens: &prompt.MaxOutputTokens}}, chatclient.Text())
	if err != nil {
		if _, complete := errors.AsType[*chatclient.OutputCompletionError](err); complete {
			err = &coreinvocation.Failure{Kind: coreinvocation.FailureFailed, Cause: err}
		}
		return "", err
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("%w: utility model returned blank text", chatclient.ErrInvalidOutput)
	}
	return text, nil
}

func recordUtilityFailure(span trace.Span, err error) {
	if err == nil {
		return
	}
	span.SetStatus(codes.Error, "utility model failed")
	switch {
	case errors.Is(err, context.Canceled):
		span.SetAttributes(telemetry.ErrorTypeKey.String("canceled"))
	case errors.Is(err, context.DeadlineExceeded):
		span.SetAttributes(telemetry.ErrorTypeKey.String("deadline_exceeded"))
	case errors.Is(err, chatclient.ErrInvalidOutput):
		span.SetAttributes(telemetry.ErrorTypeKey.String("invalid_output"))
	}
}
