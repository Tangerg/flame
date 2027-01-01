package persistence

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

const itemColumns = `h.session_id, h.run_id, h.item_id, h.occurred_at, h.payload, COALESCE(b.id, ''), COALESCE(b.model_only, 0)`
const itemFrom = `FROM history_items AS h LEFT JOIN tool_result_blobs AS b ON b.item_id = h.item_id`

const storedTranscriptColumns = itemColumns + `, COALESCE(i.origin, ''), i.blocks`

// Model-only bodies accompany a structured result. Only exports and the
// model's range reader consume that separate text.
const visibleTranscriptColumns = storedTranscriptColumns + `, CASE WHEN b.model_only = 0 THEN b.body END`
const storedTranscriptFrom = itemFrom + `
	LEFT JOIN session_inputs AS i ON i.item_id = h.item_id AND i.run_id = h.run_id AND i.session_id = h.session_id`

type storedTranscriptRow struct {
	SessionID  identity.SessionID
	RunID      identity.RunID
	ItemID     identity.ItemID
	OccurredAt int64
	Payload    transcriptItemPayload
	OffloadID  string
	ModelOnly  bool

	inputOrigin transcript.UserInputOrigin
	inputBlocks *[]transcript.ContentBlock
	displayBody sql.NullString
}

func newStoredTranscriptRow(item transcript.Item) (storedTranscriptRow, error) {
	payload, err := newTranscriptItemPayload(item)
	if err != nil {
		return storedTranscriptRow{}, err
	}
	row := storedTranscriptRow{
		SessionID: item.SessionID(), RunID: item.RunID(), ItemID: item.ID(),
		OccurredAt: item.OccurredAt().UnixNano(), Payload: payload,
	}
	if ref, ok := item.ToolResultRef(); ok {
		row.OffloadID, row.ModelOnly = ref.ID.String(), ref.ModelOnly
	}
	return row, nil
}

func (s *storedTranscriptRow) itemFields() []any {
	return []any{&s.SessionID, &s.RunID, &s.ItemID, &s.OccurredAt, itemPayload.Into(&s.Payload), &s.OffloadID, &s.ModelOnly}
}

func (s *storedTranscriptRow) fields() []any {
	return append(s.itemFields(), &s.inputOrigin, inputBlocks.OrNull().Into(&s.inputBlocks))
}

func (s *storedTranscriptRow) snapshot() (transcript.ItemSnapshot, error) {
	snapshot, err := s.decodePayload()
	if err != nil {
		return transcript.ItemSnapshot{}, fmt.Errorf("persistence: decode history item %q: %w", s.ItemID, err)
	}
	snapshot.Identity = transcript.ItemIdentity{SessionID: s.SessionID, RunID: s.RunID, ItemID: s.ItemID, OccurredAt: time.Unix(0, s.OccurredAt).UTC()}
	if s.OffloadID == "" {
		return snapshot, nil
	}
	id, err := transcript.ParseToolResultID(s.OffloadID)
	if err != nil {
		return transcript.ItemSnapshot{}, fmt.Errorf("persistence: decode history item %q offload: %w", s.ItemID, err)
	}
	call, ok := snapshot.Body.(transcript.ToolCallBody)
	if !ok {
		return transcript.ItemSnapshot{}, fmt.Errorf("persistence: history item %q has an offload identity but no tool invocation", s.ItemID)
	}
	ref := transcript.ToolResultRef{ID: id, ModelOnly: s.ModelOnly}
	call.Invocation.Offload = &ref
	if s.displayBody.Valid {
		if err := ref.ValidateResult(call.Invocation.Result); err != nil {
			return transcript.ItemSnapshot{}, fmt.Errorf("persistence: history item %q preview: %w", s.ItemID, err)
		}
		result, err := tool.TakeResult(toolcontract.NewTextOutput(s.displayBody.String))
		if err != nil {
			return transcript.ItemSnapshot{}, fmt.Errorf("persistence: history item %q body: %w", s.ItemID, err)
		}
		call.Invocation.Result = &result
	}
	snapshot.Body = call
	return snapshot, nil
}

func (s *storedTranscriptRow) restore() (transcript.Item, error) {
	snapshot, err := s.snapshot()
	if err != nil {
		return transcript.Item{}, err
	}
	item, err := transcript.RestoreItem(snapshot)
	if err != nil {
		return transcript.Item{}, fmt.Errorf("persistence: decoded history item %q: %w", s.ItemID, err)
	}
	return item, nil
}

func scanTranscriptItem(row scanRow) (transcript.Item, error) {
	var stored storedTranscriptRow
	if err := row.Scan(append(stored.fields(), &stored.displayBody)...); err != nil {
		return transcript.Item{}, fmt.Errorf("persistence: read history item %q: %w", stored.ItemID, err)
	}
	return stored.restore()
}
