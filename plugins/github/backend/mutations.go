package main

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"

	contractwire "github.com/Tangerg/flame/plugins/github/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/httpguard"
)

func decodeWriteReply[R any](method frame.Method, reply []byte) (R, error) {
	var result R
	output, err := pluginsdk.DecodeReply[framevalue.JSON](reply)
	if err != nil {
		return result, err
	}
	if err := method.ValidateOutput(output); err != nil {
		return result, err
	}
	err = output.Decode(&result)
	return result, err
}

func mutate[P, R any](ctx context.Context, c *connector, method frame.Method, invocation frame.Invocation, input P, call func(context.Context, P) (R, error)) (R, error) {
	var zero R
	prepared, err := pluginstorage.AdmitCommand[R](ctx, c.store.db, method.Name(), invocation.CommandID(), invocation.Input(), func(ctx context.Context) error {
		// Invalidation joins admission so a lost acknowledgement cannot preserve a
		// pre-write cache.
		_, err := c.store.db.Executor(ctx).ExecContext(ctx, `DELETE FROM responses`)
		return err
	})
	if err != nil {
		return zero, err
	}
	if !prepared.NewlyAdmitted() {
		return prepared.ReplayWith(func(reply []byte) (R, error) { return decodeWriteReply[R](method, reply) })
	}
	// The receipt promises an outcome from here on, so the caller can no longer
	// interrupt the write.
	ctx = context.WithoutCancel(ctx)
	value, outcomeErr := call(ctx, input)
	return settleWriteReply(ctx, prepared, method, value, outcomeErr)
}

func settleWriteReply[R any](ctx context.Context, command *pluginstorage.Admission[R], method frame.Method, value R, outcomeErr error) (R, error) {
	var zero R
	reply, err := pluginsdk.EncodeReply(value, outcomeErr, classify)
	if err != nil {
		return zero, err
	}
	result, replyErr := decodeWriteReply[R](method, reply.JSON().Bytes())
	if outcomeErr == nil && replyErr != nil {
		return settleWriteReply(ctx, command, method, zero, unusableAnswer(replyErr))
	}
	if err := command.SettleExternal(ctx, reply, nil); err != nil {
		return zero, err
	}
	return result, replyErr
}

func addWrite[P, R any](o *operations, c *connector, method frame.TypedMethod[P, R], config pluginsdk.ToolConfig, call func(context.Context, P) (R, error)) {
	contract := method.Method()
	execute := func(ctx context.Context, invocation frame.Invocation, input P) (R, error) {
		return mutate(ctx, c, contract, invocation, input, call)
	}
	model, err := pluginsdk.NewCommandTool(config, pluginsdk.ToolCommand[P, R]{
		Method: contract.Name(),
		Execute: func(ctx context.Context, invocation frame.Invocation, input P) (R, error) {
			var zero R
			wire, err := framevalue.EncodeJSON(input)
			if err != nil {
				return zero, err
			}
			if err := contract.ValidateInput(wire); err != nil {
				return zero, err
			}
			return execute(ctx, invocation, input)
		},
		DecodeReply: func(reply []byte) (R, error) { return decodeWriteReply[R](contract, reply) },
	})
	o.tools = append(o.tools, model)
	o.failures = append(o.failures, err)
	o.add(implementCommand(method, execute))
}

// sendWrite tells apart what became of a write: GitHub never received it,
// answered it, or left it unanswered and may still apply it.
func (c *connector) sendWrite(ctx context.Context, method, path string, payload any, status int) (body []byte, err error) {
	if !c.credential.configured() {
		return nil, refused(refusalCredentialRequired, "a configured token is required for writes")
	}
	var encoded []byte
	if payload != nil {
		encoded, err = json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		if len(encoded) > contractwire.MaxWriteBytes {
			return nil, invalidInput("write payload exceeds one MiB")
		}
	}
	calling, sent := httpguard.WithSendTrace(ctx)
	request, err := http.NewRequestWithContext(calling, method, apiOrigin+path, bytes.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	// No replayable body or synthetic idempotency header: GitHub does not own
	// our command key. An uncertain delivery can only read its private receipt.
	request.GetBody = nil
	c.identify(request)
	request.Header.Set("Content-Type", "application/json")
	upstream, err := c.http.Do(request)
	if err != nil && !sent() {
		return nil, refused(refusalUnreachable, "GitHub could not be reached and received nothing")
	}
	if err != nil {
		return nil, fmt.Errorf("github: write request: %w", err)
	}
	defer upstream.Body.Close()
	if upstream.StatusCode != status {
		return nil, writeRefusal(upstream)
	}
	body, err = io.ReadAll(io.LimitReader(upstream.Body, maxResponseBytes+1))
	if err != nil {
		return nil, unusableAnswer(err)
	}
	if len(body) > maxResponseBytes {
		return nil, unusableAnswer(errors.New("it exceeds four MiB"))
	}
	return body, nil
}

func unusableAnswer(cause error) error {
	return &pluginsdk.Unconfirmed{Message: "github: GitHub accepted the write, but its answer is unusable: " + cause.Error()}
}

func writeRefusal(upstream *http.Response) error {
	switch upstream.StatusCode {
	case http.StatusUnauthorized:
		return refused(refusalUnauthorized, "credential was rejected")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return accessRefusal(upstream)
	case http.StatusNotFound:
		return refused(refusalNotFound, "resource is absent or not visible to this credential")
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return refused(refusalInvalidRequest, "GitHub rejected the write parameters")
	case http.StatusConflict:
		return refused(refusalConflict, "GitHub refused the current resource state or head SHA")
	case http.StatusMethodNotAllowed:
		return refused(refusalNotAllowed, "GitHub does not allow this operation on the current resource")
	default:
		return &pluginsdk.Unconfirmed{Message: fmt.Sprintf("github: GitHub answered with HTTP status %d; the write may have been applied", upstream.StatusCode)}
	}
}

func writeValue[W, R any](ctx context.Context, c *connector, method, path string, payload any, status int, admit func(W) (R, error)) (R, error) {
	var zero R
	body, err := c.sendWrite(ctx, method, path, payload, status)
	if err != nil {
		return zero, err
	}
	if string(bytes.TrimSpace(body)) == "null" {
		return zero, unusableAnswer(errors.New("it must be an object"))
	}
	var wire W
	if err := json.Unmarshal(body, &wire); err != nil {
		return zero, unusableAnswer(err)
	}
	result, err := admit(wire)
	if err != nil {
		return zero, unusableAnswer(err)
	}
	return result, nil
}
