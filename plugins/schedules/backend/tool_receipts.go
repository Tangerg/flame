package main

import (
	"context"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
)

func toolReceipt(ctx context.Context, db framesqlite.Database, input pluginsdk.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
	switch input.Method {
	case createScheduleTool:
		return readToolReceipt(ctx, db, input, wire.Create, pluginsdk.DecodeReply[schedule.Snapshot])
	case updateScheduleTool:
		return readToolReceipt(ctx, db, input, wire.Update, pluginsdk.DecodeReply[schedule.Snapshot])
	case deleteScheduleTool:
		return readToolReceipt(ctx, db, input, wire.Delete, pluginsdk.DecodeReply[wire.DeleteResult])
	case runScheduleTool:
		return readToolReceipt(ctx, db, input, wire.RunNow, decodeRunReference)
	default:
		return pluginsdk.ToolReceipt{}, nil
	}
}

func readToolReceipt[T any](ctx context.Context, db framesqlite.Database, input pluginsdk.ReceiptRequest, method string, decode func([]byte) (T, error)) (pluginsdk.ToolReceipt, error) {
	tool := input.Method
	input.Method = method
	receipt, err := pluginstorage.ReadReceipt(ctx, db, input)
	if err != nil || !receipt.Found {
		return pluginsdk.ToolReceipt{}, err
	}
	result, err := decode(receipt.Reply)
	return pluginsdk.ToolReceiptFrom(result, err, func(cause error) error { return commandFailure(tool, cause) })
}

func decodeRunReference(reply []byte) (schedule.RunReference, error) {
	reference, err := pluginsdk.DecodeReply[schedule.RunReference](reply)
	if err != nil {
		return schedule.RunReference{}, err
	}
	return reference, reference.Validate()
}
