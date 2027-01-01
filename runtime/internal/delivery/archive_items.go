package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type blobReader struct {
	data map[string]protocol.ArchiveBlob
	used map[string]bool
}

func newBlobReader(entries []protocol.ArchiveBlob) (blobReader, error) {
	reader := blobReader{data: make(map[string]protocol.ArchiveBlob, len(entries)), used: make(map[string]bool, len(entries))}
	for _, entry := range entries {
		if _, repeated := reader.data[entry.SHA256]; repeated {
			return blobReader{}, fmt.Errorf("repeated archive blob %q", entry.SHA256)
		}
		if entry.SHA256 != protocol.ContentDigest(entry.Data) || entry.Bytes != strconv.Itoa(len(entry.Data)) || entry.MediaType == "" {
			return blobReader{}, fmt.Errorf("invalid archive blob %q", entry.SHA256)
		}
		reader.data[entry.SHA256] = entry
	}
	return reader, nil
}

func (b blobReader) read(hash string) ([]byte, error) {
	entry, ok := b.data[hash]
	if !ok {
		return nil, fmt.Errorf("missing archive blob %q", hash)
	}
	b.used[hash] = true
	return entry.Data, nil
}

func (b blobReader) blocks(values []protocol.Block) ([]transcript.ContentBlock, error) {
	blocks := make([]transcript.ContentBlock, 0, len(values))
	for _, value := range values {
		var block transcript.ContentBlock
		switch value.Kind {
		case protocol.BlockText:
			block = transcript.ContentBlock{Kind: transcript.TextContent, Text: value.Text}
		case protocol.BlockLink:
			if referenceBlock(value.URL, value.Label).Kind != protocol.BlockLink {
				return nil, errors.New("invalid link")
			}
			block = transcript.ContentBlock{Kind: transcript.ReferenceContent, Text: value.URL, Label: value.Label}
		case protocol.BlockImage, protocol.BlockAttachment:
			ref := value.Content
			if ref == nil || ref.Ref != ref.SHA256 || !ref.ExpiresAt.IsZero() || ref.Purpose != protocol.ContentAttachment || ref.Source != nil {
				return nil, errors.New("invalid attachment reference")
			}
			data, err := b.read(ref.SHA256)
			if err != nil {
				return nil, err
			}
			if ref.Bytes != strconv.Itoa(len(data)) {
				return nil, errors.New("attachment byte count differs")
			}
			block = transcript.ContentBlock{Kind: transcript.AttachmentContent, Bytes: data, MediaType: ref.MediaType, Name: ref.Name}
			if value.Kind == protocol.BlockImage {
				block.Kind = transcript.ImageContent
				block.Label = value.Label
			}
		default:
			return nil, errors.New("archive requires complete message blocks")
		}
		if err := block.Validate(); err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}

func (b blobReader) assistantBlocks(item protocol.ArchiveItem) ([]transcript.ContentBlock, error) {
	if len(item.Citations) == 0 {
		return b.blocks(item.Body.Blocks)
	}
	var blocks []transcript.ContentBlock
	first := 0
	for _, source := range item.Citations {
		if source.Block < first || source.Block >= len(item.Body.Blocks) || len(source.Values) == 0 || len(source.Values) >= len(item.Body.Blocks)-source.Block {
			return nil, errors.New("invalid citation position")
		}
		parts, err := b.blocks(item.Body.Blocks[first : source.Block+1])
		if err != nil {
			return nil, err
		}
		part := &parts[len(parts)-1]
		part.Citations = source.Values
		if err := part.Validate(); err != nil {
			return nil, err
		}
		blocks = append(blocks, parts...)
		first = source.Block + 1 + len(source.Values)
	}
	rest, err := b.blocks(item.Body.Blocks[first:])
	return append(blocks, rest...), err
}

type archiveItems struct {
	out      *sessions.Snapshot
	runs     map[string]run.Run
	blobs    blobReader
	children map[string][]identity.RunID
}

func restoreArchiveItems(out *sessions.Snapshot, art protocol.Archive, runs map[string]run.Run) error {
	blobs, err := newBlobReader(art.Blobs)
	if err != nil {
		return err
	}
	items := &archiveItems{
		out: out, runs: runs, blobs: blobs,
		children: make(map[string][]identity.RunID),
	}
	for _, record := range art.Runs {
		if record.SpawnedByItemID != "" {
			items.children[record.SpawnedByItemID] = append(items.children[record.SpawnedByItemID], runs[record.ID].ID())
		}
	}
	unapplied := make(map[string]bool, len(art.UnappliedInputs))
	for _, value := range art.UnappliedInputs {
		d := value.Delivery
		id, err := identity.ParseItem(d.UserItemID)
		if err != nil {
			return err
		}
		root, found := runs[d.RootRunID]
		if !found || unapplied[d.UserItemID] || d.Origin != protocol.DeliverySteer {
			return fmt.Errorf("invalid unapplied input %q", id)
		}
		input, err := blobs.input(value, root, id, time.Time{})
		if err != nil {
			return fmt.Errorf("input %q: %w", id, err)
		}
		if !equivalentJSON(d, presentDelivery(input)) {
			return fmt.Errorf("input %q: invalid disposition", id)
		}
		unapplied[d.UserItemID] = true
		out.Inputs = append(out.Inputs, input)
	}
	for _, value := range art.Items {
		if unapplied[value.ID] {
			return fmt.Errorf("unapplied input %q already has an item", value.ID)
		}
		if err := items.restore(value); err != nil {
			return fmt.Errorf("item %q: %w", value.ID, err)
		}
	}
	if len(blobs.used) != len(blobs.data) {
		return errors.New("orphaned archive evidence")
	}
	// A steer can be admitted well before its Item. Restore assigns new
	// local sequences in admission order, independent of transcript order.
	slices.SortFunc(out.Inputs, func(a, b sessions.InputRecord) int { return cmp.Compare(a.Sequence, b.Sequence) })
	for i := 1; i < len(out.Inputs); i++ {
		if out.Inputs[i].Sequence == out.Inputs[i-1].Sequence {
			return errors.New("duplicate input sequence")
		}
	}
	return nil
}

func (a *archiveItems) restore(value protocol.ArchiveItem) error {
	if value.Kind != protocol.ItemAssistant && len(value.Citations) != 0 || (value.Kind == protocol.ItemCompaction) != (value.Compaction != nil) {
		return errors.New("evidence belongs to a different item kind")
	}
	owner, found := a.runs[value.RunID]
	if !found {
		return fmt.Errorf("unknown run %q", value.RunID)
	}
	if value.State == protocol.ItemOpen || value.FinishedAt.IsZero() || value.FinishedAt.Before(value.CreatedAt) {
		return errors.New("invalid settlement")
	}
	itemID, err := identity.ParseItem(value.ID)
	if err != nil {
		return err
	}
	row := sessions.ItemRecord{Children: a.children[value.ID]}
	snapshot := transcript.ItemSnapshot{
		Identity: transcript.ItemIdentity{SessionID: a.out.Session.ID(), RunID: owner.ID(), ItemID: itemID, OccurredAt: value.CreatedAt},
		Status:   transcript.ItemCompleted,
	}
	if value.State == protocol.ItemFailed || value.State == protocol.ItemCanceled {
		snapshot.Status = transcript.ItemIncomplete
	}
	if err := restoreArchiveDecision(&snapshot, value); err != nil {
		return err
	}
	if err := a.restoreBody(&snapshot, value, owner, &row); err != nil {
		return err
	}
	row.Item, err = transcript.RestoreItem(snapshot)
	if err != nil {
		return err
	}
	// Check the same metadata that the live Item presents, without expanding
	// the recorded output into a second set of result blocks.
	projection := itemProjection{reference: archiveReference, children: true}
	check, err := projection.item(context.Background(), row, snapshot.Body)
	if err != nil {
		return err
	}
	if !equivalentJSON(check.Body, value.Body) || check.State != value.State || check.Kind != value.Kind || !check.FinishedAt.Equal(value.FinishedAt) {
		return errors.New("does not match the recorded evidence")
	}
	a.out.Items = append(a.out.Items, row.Item)
	return nil
}

func (a *archiveItems) restoreBody(snapshot *transcript.ItemSnapshot, value protocol.ArchiveItem, owner run.Run, row *sessions.ItemRecord) error {
	switch value.Kind {
	case protocol.ItemUser:
		record := protocol.InputRecord{Delivery: *value.Body.Delivery, Blocks: value.Body.Blocks}
		input, err := a.blobs.input(record, owner, snapshot.Identity.ItemID, value.CreatedAt)
		if err != nil {
			return err
		}
		snapshot.Body, row.Delivery = input.Body, &input
		a.out.Inputs = append(a.out.Inputs, input)
		return nil
	case protocol.ItemAssistant:
		blocks, err := a.blobs.assistantBlocks(value)
		if err != nil {
			return err
		}
		phase, known := messagePhases.domain(value.Body.Phase)
		if !known {
			return errors.New("invalid response phase")
		}
		snapshot.Body = transcript.AgentMessageBody{Phase: phase, Content: blocks}
		return nil
	case protocol.ItemCompaction:
		compaction := conversation.Compaction{Summary: value.Body.Summary, CoveredMessages: value.Compaction.CoveredMessages}
		for index, encoded := range value.Compaction.Replay {
			message, err := restoreArchiveMessage(encoded)
			if err != nil {
				return fmt.Errorf("replayed message %d: %w", index, err)
			}
			compaction.Replay = append(compaction.Replay, message)
		}
		snapshot.Body = transcript.CompactionBody{Compaction: compaction}
		return nil
	case protocol.ItemQuestion, protocol.ItemPlanReview:
		return restoreArchivePrompt(snapshot, value)
	case protocol.ItemTool:
		return a.blobs.restoreTool(snapshot, value, a.out)
	default:
		return errors.New("unsupported item kind")
	}
}

func (b blobReader) input(value protocol.InputRecord, r run.Run, item identity.ItemID, applied time.Time) (sessions.InputRecord, error) {
	var rec sessions.InputRecord
	d := value.Delivery
	rec.ItemID, rec.RootRunID, rec.AcceptedAt, rec.AppliedAt = item, r.ID(), d.AcceptedAt, applied
	rec.RootUpdatedAt = r.UpdatedAt()
	rec.Outcome, _ = r.Outcome()
	sequence, err := archiveNumber(d.Sequence)
	if err != nil || sequence == 0 || d.AcceptedAt.IsZero() || !r.Lineage().IsRoot() {
		return rec, errors.New("invalid admission")
	}
	rec.Sequence = sequence
	switch d.Origin {
	case protocol.DeliveryOpening:
		rec.Body.Origin = transcript.UserInputOpening
	case protocol.DeliveryResponse:
		rec.Body.Origin = transcript.UserInputResume
	case protocol.DeliverySteer:
		rec.Body.Origin = transcript.UserInputSteer
	default:
		return rec, errors.New("invalid origin")
	}
	switch d.Observation {
	case protocol.ObservationIncluded:
		rec.Evidence = sessions.InputIncluded
	case protocol.ObservationUnknown:
		rec.Evidence = sessions.InputDispatched
	}
	rec.Body.Content, err = b.blocks(value.Blocks)
	if err != nil {
		return rec, err
	}
	if err := rec.Body.Validate(); err != nil {
		return rec, err
	}
	return rec, nil
}
