package persistence

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/sqljson"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

var storedInvocation = sqljson.New[framecall.Invocation]("invocation")

// A plugin may still carry out what a Tool call asked for when the Session of
// the call is gone, so the caller belongs to no Session.
func pluginToolCallersSchema() string {
	return `CREATE TABLE IF NOT EXISTS plugin_tool_callers (
		` + storedInvocation.Definition() + `,
		call_id TEXT GENERATED ALWAYS AS (json_extract(invocation, '$.id')) STORED NOT NULL UNIQUE
	)`
}

func (t *ToolInvocationStore) retainCaller(ctx context.Context, caller framecall.Invocation) error {
	return t.db.write(ctx, func(ctx context.Context) error {
		if _, err := t.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_tool_callers(invocation) VALUES(?) ON CONFLICT(call_id) DO NOTHING`, storedInvocation.Of(caller)); err != nil {
			return err
		}
		retained, _, err := t.ToolCaller(ctx, caller.ID)
		if err != nil {
			return err
		}
		if retained != caller {
			return plugin.ErrCommandConflict
		}
		return nil
	})
}

func (t *ToolInvocationStore) ToolCaller(ctx context.Context, callID string) (framecall.Invocation, bool, error) {
	return scopedPair(ctx, t.db.read, func(ctx context.Context) (framecall.Invocation, bool, error) {
		var caller framecall.Invocation
		err := t.db.connection(ctx).QueryRowContext(ctx, `SELECT invocation FROM plugin_tool_callers WHERE call_id=?`, callID).Scan(storedInvocation.Into(&caller))
		if errors.Is(err, sql.ErrNoRows) {
			return framecall.Invocation{}, false, nil
		}
		return caller, err == nil, err
	})
}
