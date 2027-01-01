package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
)

func (s *SessionStore) TrajectoryExportSize(ctx context.Context, sessionID identity.SessionID) (records, bytes int64, err error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (records, bytes int64, err error) {
		// Count each attachment at its base64 size in the export budget,
		// independently of its binary storage.
		const query = `SELECT COALESCE(SUM(records), 0), COALESCE(SUM(bytes), 0) FROM (
		SELECT COUNT(*) records, SUM(octet_length(title) + COALESCE(octet_length(` + workspaceAddress + `),0)
			+ octet_length(id) + octet_length(parent_id) + octet_length(reasoning_effort)
			+ octet_length(provider) + octet_length(model)) bytes FROM sessions WHERE id = ?1
		UNION ALL SELECT COUNT(*), SUM(octet_length(message)) FROM messages WHERE session_id = ?1
		UNION ALL SELECT COUNT(*), SUM(octet_length(h.payload) + octet_length(h.item_id)
			+ octet_length(h.run_id) + octet_length(h.session_id)
			+ COALESCE(octet_length(i.origin) + octet_length(i.blocks)
				+ (SELECT COALESCE(SUM(((octet_length(m.data) + 2) / 3) * 4), 0)
			   FROM input_media m WHERE m.item_id=i.item_id), 0))
			` + storedTranscriptFrom + ` WHERE h.session_id = ?1
		UNION ALL SELECT COUNT(*), SUM(COALESCE(octet_length(ending),0)
			+ COALESCE(octet_length(imported_usage),0) + octet_length(capabilities)
			+ octet_length(run_id) + octet_length(session_id)
			+ COALESCE(octet_length(spawned_by_item_id) + octet_length(parent_run_id), 0)
			+ octet_length(root_run_id) + octet_length(reasoning_effort)
			+ octet_length(state)
			+ octet_length(provider) + octet_length(model)) FROM runs WHERE session_id = ?1
		UNION ALL SELECT COUNT(*), SUM(octet_length(body)
			+ octet_length(id)) FROM tool_result_blobs WHERE session_id = ?1
		UNION ALL SELECT COUNT(*), SUM(octet_length(content)) FROM session_plans JOIN plan_documents ON digest = document WHERE session_id = ?1
		UNION ALL SELECT COUNT(*), SUM(octet_length(id) + COALESCE(octet_length(run_id),0) + octet_length(state)
			+ octet_length(provider) + octet_length(model) + octet_length(served_model)
			+ octet_length(request) + COALESCE(octet_length(response),0) + octet_length(failure)) FROM visible_model_calls WHERE session_id = ?1
		UNION ALL SELECT COUNT(*), SUM(octet_length(call_id) + octet_length(source_call_id) + octet_length(effect)
			+ octet_length(item_id) + octet_length(run_id) + octet_length(segment_id) + octet_length(state)) FROM tool_invocations WHERE session_id = ?1 AND started_at IS NOT NULL
		UNION ALL SELECT COUNT(*), SUM(octet_length(content) + octet_length(session_id)
			+ octet_length(run_id) + octet_length(item_id) + octet_length(command_id)
			+ COALESCE(octet_length(component),0) + octet_length(installation) + octet_length(release)
   + octet_length(contribution) + octet_length(contract) + octet_length(position)
   + octet_length(digest) + octet_length(contract_digest)) FROM session_annotations WHERE session_id = ?1
	)`
		if err = s.db.connection(ctx).QueryRowContext(ctx, query, sessionID).Scan(&records, &bytes); err != nil {
			err = fmt.Errorf("persistence: measure trajectory export: %w", err)
		}
		return records, bytes, err
	})
}
