package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/go-sdk/jsonrpc"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

// callStatus is the HTTP status of one Tool call. When a connection fails, its
// error can carry the status of another request.
type callStatus struct{ code atomic.Int64 }

type callStatusKey struct{}

func recordCallStatus(request *http.Request, response *http.Response) {
	status, calling := request.Context().Value(callStatusKey{}).(*callStatus)
	if calling && request.Method == http.MethodPost {
		status.code.Store(int64(response.StatusCode))
	}
}

// markUnanswered asserts an unknown outcome for a Tool call that was sent and
// never answered. Every other failure belongs to a call that has ended.
func markUnanswered(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
		if _, call := request.GetParams().(*sdk.CallToolParams); !call {
			return next(ctx, method, request)
		}
		if err := frame.ContextError(ctx); err != nil {
			return nil, err
		}
		var status callStatus
		result, err := next(context.WithValue(ctx, callStatusKey{}, &status), method, request)
		if err == nil || sdk.RequestNotSent(err) {
			return result, err
		}
		// Announcing a cancellation is a request of its own with its own status.
		if ctx.Err() == nil {
			if _, replied := errors.AsType[*jsonrpc.Error](err); replied && !errors.Is(err, sdk.ErrConnectionClosed) {
				return nil, err
			}
			switch code := status.code.Load(); {
			case code >= http.StatusInternalServerError:
				return nil, fmt.Errorf("the server answered with HTTP status %d, so the tool may have run: %w", code, err)
			case code >= http.StatusMultipleChoices:
				return nil, err
			}
		}
		return nil, fmt.Errorf("%w: %w", frame.ErrOutcomeUnknown, err)
	}
}
