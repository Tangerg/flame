package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
)

func toolReceipt(ctx context.Context, db framesqlite.Database, input pluginmcp.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
	switch input.Method {
	case createScheduleTool:
		return readToolReceipt(ctx, db, input, wire.Create, pluginmcp.DecodeReply[schedule.Snapshot])
	case updateScheduleTool:
		return readToolReceipt(ctx, db, input, wire.Update, pluginmcp.DecodeReply[schedule.Snapshot])
	case deleteScheduleTool:
		return readToolReceipt(ctx, db, input, wire.Delete, pluginmcp.DecodeReply[wire.DeleteResult])
	case runScheduleTool:
		return readToolReceipt(ctx, db, input, wire.RunNow, decodeRunReference)
	default:
		return pluginsdk.ToolReceipt{}, nil
	}
}

func readToolReceipt[T any](ctx context.Context, db framesqlite.Database, input pluginmcp.ReceiptRequest, method string, decode func([]byte) (T, error)) (pluginsdk.ToolReceipt, error) {
	tool := input.Method
	input.Method = method
	receipt, err := pluginstorage.ReadReceipt(ctx, db, input)
	if err != nil || !receipt.Found {
		return pluginsdk.ToolReceipt{}, err
	}
	result, err := decode(receipt.Reply)
	return pluginsdk.ToolReceiptFrom(result, err, func(cause error) error { return commandFailure(tool, cause) })
}

func decodeRunReference(reply []byte) (scheduling.RunReference, error) {
	reference, err := pluginmcp.DecodeReply[scheduling.RunReference](reply)
	if err != nil {
		return scheduling.RunReference{}, err
	}
	return reference, errors.Join(identity.ValidateSession(reference.SessionID), identity.ValidateRun(reference.RunID))
}
