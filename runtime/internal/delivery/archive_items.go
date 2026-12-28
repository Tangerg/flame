package delivery

import (
	"context"
	"errors"
	"fmt"
	"strconv"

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

func (b blobReader) read(hash string) ([]byte, error) {
	entry, ok := b.data[hash]
	if !ok {
		return nil, errors.New("missing archive blob")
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
			if ref == nil || ref.Ref != ref.SHA256 || !ref.ExpiresAt.IsZero() || ref.Purpose != "attachment" || ref.Source != nil {
				return nil, errors.New("invalid attachment reference")
			}
			bytes, err := b.read(ref.SHA256)
			if err != nil {
				return nil, err
			}
			if ref.Bytes != strconv.Itoa(len(bytes)) {
				return nil, errors.New("attachment byte count differs")
			}
			block = transcript.ContentBlock{Kind: transcript.AttachmentContent, Bytes: bytes, MediaType: ref.MediaType, Name: ref.Name}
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

func restoreArchiveItems(out *sessions.Snapshot, art protocol.Archive, runs map[string]run.Run) error {
	blobs := blobReader{data: make(map[string]protocol.ArchiveBlob), used: make(map[string]bool)}
	for _, entry := range art.Blobs {
		if _, ok := blobs.data[entry.SHA256]; ok || entry.SHA256 != protocol.ContentDigest(entry.Data) || entry.Bytes != strconv.Itoa(len(entry.Data)) || entry.MediaType == "" {
			return errors.New("invalid or repeated archive blob")
		}
		blobs.data[entry.SHA256] = entry
	}
	inputs := make(map[string]*sessions.InputRecord)
	openings := make(map[string]string)
	out.Inputs = make([]sessions.InputRecord, len(art.Inputs))
	var seq int64
	for i, value := range art.Inputs {
		d := value.Delivery
		r, ok := runs[d.RootRunID]
		if !ok || !r.Lineage().IsRoot() || inputs[d.UserItemID] != nil {
			return errors.New("invalid input ownership")
		}
		record, err := blobs.input(value, r)
		if err != nil {
			return err
		}
		if record.Sequence <= seq {
			return errors.New("invalid input order")
		}
		seq = record.Sequence
		if d.Origin == protocol.DeliveryOpening {
			if openings[d.RootRunID] != "" {
				return errors.New("duplicate opening")
			}
			openings[d.RootRunID] = d.UserItemID
		}
		out.Inputs[i] = record
		inputs[d.UserItemID] = &out.Inputs[i]
	}
	children := map[string][]identity.RunID{}
	for _, r := range art.Runs {
		if r.OpeningItemID != openings[r.ID] {
			return errors.New("inconsistent opening item")
		}
		if r.SpawnedByItemID != "" {
			children[r.SpawnedByItemID] = append(children[r.SpawnedByItemID], runs[r.ID].ID())
		}
	}
	results := map[string]protocol.ArchiveResult{}
	for _, result := range art.ToolResults {
		if _, ok := results[result.ItemID]; ok {
			return errors.New("duplicate tool evidence")
		}
		results[result.ItemID] = result
	}
	var ordinal int64
	prior := map[string]identity.ItemID{}
	verifier := archiveBlobs{}
	projection := itemProjection{reference: verifier.reference, children: true}
	for _, value := range art.Items {
		if value.Kind != protocol.ItemAssistant && len(value.Citations) != 0 || (value.Kind == protocol.ItemCompaction) != (value.Compaction != nil) {
			return errors.New("archive evidence belongs to a different item kind")
		}
		r, ok := runs[value.RunID]
		if !ok {
			return errors.New("item refers to an unknown run")
		}
		order, err := archiveNumber(value.Ordinal)
		if err != nil || order <= ordinal {
			return errors.New("invalid item order")
		}
		ordinal = order
		revision, err := archiveNumber(value.Revision)
		if err != nil || revision == 0 {
			return errors.New("invalid item revision")
		}
		if value.State == protocol.ItemOpen || value.FinishedAt.IsZero() || value.FinishedAt.Before(value.CreatedAt) {
			return errors.New("invalid item settlement")
		}
		itemID, err := identity.ParseItem(value.ID)
		if err != nil {
			return err
		}
		snap := transcript.ItemSnapshot{Identity: transcript.ItemIdentity{SessionID: out.Session.ID(), RunID: r.ID(), ItemID: itemID, OccurredAt: value.CreatedAt}, Status: transcript.ItemCompleted}
		if value.State == protocol.ItemFailed || value.State == protocol.ItemCanceled {
			snap.Status = transcript.ItemIncomplete
		}
		row := sessions.ItemRecord{Revision: revision, Children: children[value.ID]}
		row.Position.Ordinal = order
		strand := "root"
		if !r.Lineage().IsRoot() {
			strand = value.RunID
		}
		if input := inputs[value.ID]; input != nil && value.Kind != protocol.ItemUser {
			return errors.New("input identity collides with another item")
		}
		if err := restoreArchiveDecision(&snap, value); err != nil {
			return err
		}
		switch value.Kind {
		case protocol.ItemUser:
			delivery := inputs[value.ID]
			if delivery == nil || delivery.RootRunID != r.ID() || !delivery.AppliedAt.Equal(value.CreatedAt) {
				return errors.New("user message has no matching admitted input")
			}
			row.Delivery = delivery
			snap.Body = transcript.UserMessageBody{Origin: delivery.Origin, Content: delivery.Blocks}
			delete(inputs, value.ID)
		case protocol.ItemAssistant:
			blocks, err := blobs.assistantBlocks(value)
			if err != nil {
				return err
			}
			phase, ok := messagePhases.domain(value.Body.Phase)
			if !ok {
				return errors.New("invalid response phase")
			}
			snap.Body = transcript.AgentMessageBody{Phase: phase, Content: blocks}
		case protocol.ItemCompaction:
			row.ThroughItemID = prior[strand]
			compaction := conversation.Compaction{Summary: value.Body.Summary, CoveredMessages: value.Compaction.CoveredMessages}
			for _, encoded := range value.Compaction.Replay {
				message, err := restoreArchiveMessage(encoded)
				if err != nil {
					return fmt.Errorf("compaction %q: %w", value.ID, err)
				}
				compaction.Replay = append(compaction.Replay, message)
			}
			snap.Body = transcript.CompactionBody{Compaction: compaction}
		case protocol.ItemQuestion, protocol.ItemPlanReview:
			snap.Status = transcript.ItemCompleted
			if err := restoreArchivePrompt(&snap, value); err != nil {
				return err
			}
		case protocol.ItemTool:
			result, ok := results[value.ID]
			if !ok {
				return errors.New("missing archived invocation")
			}
			delete(results, value.ID)
			if err := blobs.restoreTool(&snap, value, result, out); err != nil {
				return err
			}
		default:
			return errors.New("unsupported archive item kind")
		}
		restored, err := transcript.RestoreItem(snap)
		if err != nil {
			return err
		}
		row.Item = restored
		// The same projection as items.get checks the cross-links, decisions,
		// submitted arguments, result bytes and displayed terminal state.
		check, err := projection.publicItem(context.Background(), row)
		if err != nil {
			return err
		}
		// The archived invocation owns the edit. Its optional copy on the
		// public Item must agree whenever the archive includes it.
		if len(value.Body.EditedArguments) == 0 {
			check.Body.EditedArguments = nil
		}
		if !equivalentJSON(check.Body, value.Body) || check.State != value.State || check.Kind != value.Kind || !check.FinishedAt.Equal(value.FinishedAt) {
			return fmt.Errorf("item %q does not match the recorded evidence", value.ID)
		}
		prior[strand] = itemID
		out.Items = append(out.Items, restored)
	}
	for _, entry := range inputs {
		if !entry.AppliedAt.IsZero() {
			return errors.New("missing applied message")
		}
	}
	for _, blob := range verifier.values {
		if _, err := blobs.read(blob.SHA256); err != nil {
			return err
		}
	}
	if len(blobs.used) != len(blobs.data) || len(results) != 0 {
		return errors.New("orphaned archive evidence")
	}
	return nil
}

func (b blobReader) input(value protocol.InputRecord, r run.Run) (sessions.InputRecord, error) {
	var rec sessions.InputRecord
	d := value.Delivery
	item, err := identity.ParseItem(d.UserItemID)
	if err != nil {
		return rec, err
	}
	rec.ItemID, rec.RootRunID, rec.AcceptedAt = item, r.ID(), d.AcceptedAt
	rec.RootFinishedAt = r.FinishedAt()
	rec.Outcome, _ = r.Outcome()
	rec.Sequence, err = archiveNumber(d.Sequence)
	if err != nil || d.AcceptedAt.IsZero() {
		return rec, errors.New("invalid input admission")
	}
	switch d.Origin {
	case protocol.DeliveryOpening:
		rec.Origin = transcript.UserInputOpening
	case protocol.DeliveryResponse:
		rec.Origin = transcript.UserInputResume
	case protocol.DeliverySteer:
		rec.Origin = transcript.UserInputSteer
	default:
		return rec, errors.New("invalid input origin")
	}
	if d.Disposition == protocol.InputApplied {
		rec.AppliedAt = d.ResolvedAt
	}
	switch d.Observation {
	case protocol.ObservationIncluded:
		rec.Evidence = sessions.InputIncluded
	case protocol.ObservationUnknown:
		rec.Evidence = sessions.InputDispatched
	}
	if !equivalentJSON(d, presentDelivery(rec)) {
		return rec, errors.New("invalid input disposition")
	}
	rec.Blocks, err = b.blocks(value.Blocks)
	if err != nil || len(rec.Blocks) == 0 {
		return rec, errors.New("invalid admitted input")
	}
	for _, block := range rec.Blocks {
		if err := block.ValidateUserInput(); err != nil {
			return rec, err
		}
	}
	return rec, nil
}
