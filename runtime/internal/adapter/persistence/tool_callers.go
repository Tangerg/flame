package persistence

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// A plugin may still carry out what a Tool call asked for when the Session of
// the call is gone, so the caller belongs to no Session.
const pluginToolCallersSchema = `CREATE TABLE IF NOT EXISTS plugin_tool_callers (
	invocation TEXT NOT NULL CHECK (json_valid(invocation)),
	call_id TEXT GENERATED ALWAYS AS (json_extract(invocation, '$.id')) STORED NOT NULL UNIQUE
)`

func (t *ToolInvocationStore) retainCaller(ctx context.Context, caller framecall.Invocation) error {
	encoded, err := encodeStoredJSON(caller)
	if err != nil {
		return err
	}
	return t.db.write(ctx, func(ctx context.Context) error {
		if _, err := t.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_tool_callers(invocation) VALUES(?) ON CONFLICT(call_id) DO NOTHING`, string(encoded)); err != nil {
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
		var encoded []byte
		err := t.db.connection(ctx).QueryRowContext(ctx, `SELECT invocation FROM plugin_tool_callers WHERE call_id=?`, callID).Scan(&encoded)
		if errors.Is(err, sql.ErrNoRows) {
			return framecall.Invocation{}, false, nil
		}
		if err != nil {
			return framecall.Invocation{}, false, err
		}
		var caller framecall.Invocation
		if err := decodeStoredJSON(encoded, &caller); err != nil {
			return framecall.Invocation{}, false, err
		}
		return caller, true, nil
	})
}
