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

// archiveItems restores the items of an archive in their recorded order. Every
// input, tool result and blob of the archive must belong to one of them.
type archiveItems struct {
	out        *sessions.Snapshot
	runs       map[string]run.Run
	blobs      blobReader
	inputs     map[string]*sessions.InputRecord
	results    map[string]protocol.ArchiveResult
	children   map[string][]identity.RunID
	ordinal    int64
	latest     map[identity.RunID]identity.ItemID // by strand
	referenced *archiveBlobs
	projection itemProjection
}

func restoreArchiveItems(out *sessions.Snapshot, art protocol.Archive, runs map[string]run.Run) error {
	blobs, err := newBlobReader(art.Blobs)
	if err != nil {
		return err
	}
	referenced := &archiveBlobs{}
	items := &archiveItems{
		out: out, runs: runs, blobs: blobs,
		inputs:   make(map[string]*sessions.InputRecord, len(art.Inputs)),
		results:  make(map[string]protocol.ArchiveResult, len(art.ToolResults)),
		children: make(map[string][]identity.RunID),
		latest:   make(map[identity.RunID]identity.ItemID),

		referenced: referenced,
		projection: itemProjection{reference: referenced.reference, children: true},
	}
	openings, err := items.collectInputs(art.Inputs)
	if err != nil {
		return err
	}
	if err := items.collectChildren(art.Runs, openings); err != nil {
		return err
	}
	for _, result := range art.ToolResults {
		if _, duplicate := items.results[result.ItemID]; duplicate {
			return fmt.Errorf("item %q: duplicate tool evidence", result.ItemID)
		}
		items.results[result.ItemID] = result
	}
	for _, value := range art.Items {
		if err := items.restore(value); err != nil {
			return fmt.Errorf("item %q: %w", value.ID, err)
		}
	}
	return items.settle()
}

// collectInputs returns the item that opened each root run.
func (a *archiveItems) collectInputs(values []protocol.InputRecord) (map[string]string, error) {
	openings := make(map[string]string)
	a.out.Inputs = make([]sessions.InputRecord, len(values))
	var sequence int64
	for i, value := range values {
		delivery := value.Delivery
		record, err := a.input(value)
		if err == nil && record.Sequence <= sequence {
			err = errors.New("invalid order")
		}
		if err == nil && delivery.Origin == protocol.DeliveryOpening && openings[delivery.RootRunID] != "" {
			err = errors.New("duplicate opening")
		}
		if err != nil {
			return nil, fmt.Errorf("input %q: %w", delivery.UserItemID, err)
		}
		sequence = record.Sequence
		if delivery.Origin == protocol.DeliveryOpening {
			openings[delivery.RootRunID] = delivery.UserItemID
		}
		a.out.Inputs[i] = record
		a.inputs[delivery.UserItemID] = &a.out.Inputs[i]
	}
	return openings, nil
}

func (a *archiveItems) input(value protocol.InputRecord) (sessions.InputRecord, error) {
	root, found := a.runs[value.Delivery.RootRunID]
	if !found || !root.Lineage().IsRoot() || a.inputs[value.Delivery.UserItemID] != nil {
		return sessions.InputRecord{}, errors.New("invalid ownership")
	}
	return a.blobs.input(value, root)
}

func (a *archiveItems) collectChildren(records []protocol.ArchiveRun, openings map[string]string) error {
	for _, record := range records {
		if record.OpeningItemID != openings[record.ID] {
			return fmt.Errorf("run %q: inconsistent opening item", record.ID)
		}
		if record.SpawnedByItemID != "" {
			a.children[record.SpawnedByItemID] = append(a.children[record.SpawnedByItemID], a.runs[record.ID].ID())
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
	row, err := a.row(value)
	if err != nil {
		return err
	}
	if value.State == protocol.ItemOpen || value.FinishedAt.IsZero() || value.FinishedAt.Before(value.CreatedAt) {
		return errors.New("invalid settlement")
	}
	itemID, err := identity.ParseItem(value.ID)
	if err != nil {
		return err
	}
	// Roots continue one conversation. A child has its own.
	var strand identity.RunID
	if owner.Lineage().IsChild() {
		strand = owner.ID()
	}
	if value.Kind == protocol.ItemCompaction {
		row.ThroughItemID = a.latest[strand]
	}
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
	if err := a.restoreBody(&snapshot, value, row.Delivery); err != nil {
		return err
	}
	row.Item, err = transcript.RestoreItem(snapshot)
	if err != nil {
		return err
	}
	// The same projection as items.get checks the cross-links, decisions,
	// submitted arguments, result bytes and displayed terminal state.
	check, err := a.projection.publicItem(context.Background(), row)
	if err != nil {
		return err
	}
	// The archived invocation owns the edit. Its optional copy on the
	// public Item must agree whenever the archive includes it.
	if len(value.Body.EditedArguments) == 0 {
		check.Body.EditedArguments = nil
	}
	if !equivalentJSON(check.Body, value.Body) || check.State != value.State || check.Kind != value.Kind || !check.FinishedAt.Equal(value.FinishedAt) {
		return errors.New("does not match the recorded evidence")
	}
	a.latest[strand] = itemID
	a.out.Items = append(a.out.Items, row.Item)
	return nil
}

// row places an item and takes the input that a user message delivers.
func (a *archiveItems) row(value protocol.ArchiveItem) (sessions.ItemRecord, error) {
	order, err := archiveNumber(value.Ordinal)
	if err != nil || order <= a.ordinal {
		return sessions.ItemRecord{}, errors.New("invalid order")
	}
	a.ordinal = order
	revision, err := archiveNumber(value.Revision)
	if err != nil || revision == 0 {
		return sessions.ItemRecord{}, errors.New("invalid revision")
	}
	row := sessions.ItemRecord{Revision: revision, Children: a.children[value.ID]}
	row.Position.Ordinal = order
	input := a.inputs[value.ID]
	switch {
	case value.Kind != protocol.ItemUser && input != nil:
		return sessions.ItemRecord{}, errors.New("input identity collides with another item")
	case value.Kind == protocol.ItemUser:
		if input == nil || input.RootRunID != a.runs[value.RunID].ID() || !input.AppliedAt.Equal(value.CreatedAt) {
			return sessions.ItemRecord{}, errors.New("user message has no matching admitted input")
		}
		row.Delivery = input
		delete(a.inputs, value.ID)
	}
	return row, nil
}

func (a *archiveItems) restoreBody(snapshot *transcript.ItemSnapshot, value protocol.ArchiveItem, delivery *sessions.InputRecord) error {
	switch value.Kind {
	case protocol.ItemUser:
		snapshot.Body = transcript.UserMessageBody{Origin: delivery.Origin, Content: delivery.Blocks}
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
		snapshot.Status = transcript.ItemCompleted
		return restoreArchivePrompt(snapshot, value)
	case protocol.ItemTool:
		result, found := a.results[value.ID]
		if !found {
			return errors.New("missing archived invocation")
		}
		delete(a.results, value.ID)
		return a.blobs.restoreTool(snapshot, value, result, a.out)
	default:
		return errors.New("unsupported item kind")
	}
}

// settle refuses evidence that no item has claimed.
func (a *archiveItems) settle() error {
	for _, input := range a.out.Inputs {
		if _, unclaimed := a.inputs[input.ItemID.String()]; unclaimed && !input.AppliedAt.IsZero() {
			return fmt.Errorf("input %q: missing applied message", input.ItemID)
		}
	}
	for _, blob := range a.referenced.values {
		if _, err := a.blobs.read(blob.SHA256); err != nil {
			return err
		}
	}
	if len(a.blobs.used) != len(a.blobs.data) || len(a.results) != 0 {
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
		return rec, errors.New("invalid admission")
	}
	switch d.Origin {
	case protocol.DeliveryOpening:
		rec.Origin = transcript.UserInputOpening
	case protocol.DeliveryResponse:
		rec.Origin = transcript.UserInputResume
	case protocol.DeliverySteer:
		rec.Origin = transcript.UserInputSteer
	default:
		return rec, errors.New("invalid origin")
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
		return rec, errors.New("invalid disposition")
	}
	rec.Blocks, err = b.blocks(value.Blocks)
	if err != nil || len(rec.Blocks) == 0 {
		return rec, errors.New("invalid content")
	}
	for _, block := range rec.Blocks {
		if err := block.ValidateUserInput(); err != nil {
			return rec, err
		}
	}
	return rec, nil
}
