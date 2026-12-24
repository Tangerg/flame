package conversation

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
)

func (r Run) Validate() error {
	var problems []error
	if err := r.Lineage.validate(r.ID); err != nil {
		problems = append(problems, err)
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
}

func (r RunLineage) validate(runID string) error {
	switch r.kind {
	case rootRunLineage:
		if r.spawnedByBlockID != "" || r.parentRunID != "" || r.rootRunID != "" {
			return errors.New("root run lineage carries child identity")
		}
		return nil
	case childRunLineage:
	case 0:
		return errors.New("run lineage is not initialized")
	default:
		return errors.New("run lineage kind is unknown")
	}
	switch {
	case r.parentRunID == runID:
		return errors.New("run lineage names itself as parent")
	case r.rootRunID == runID:
		return errors.New("run lineage names itself as root")
	default:
		return nil
	}
}

func (b Block) Validate() error {
	completed := b.Status != BlockStatusRunning
	if err := b.validateEnvelope(completed); err != nil {
		return err
	}
	if err := b.validateAttachments(); err != nil {
		return err
	}
	return b.validateProjection()
}

func (b Block) validateStatus(completed bool) error {
	if !slices.Contains([]BlockStatus{BlockStatusRunning, BlockStatusCompleted, BlockStatusIncomplete}, b.Status) {
		return fmt.Errorf("block %s has invalid status %q", b.ID, b.Status)
	}
	if completed == (b.Status == BlockStatusRunning) {
		return fmt.Errorf("block %s status %q disagrees with its event lifecycle", b.ID, b.Status)
	}
	if !slices.Contains([]BlockKind{BlockUser, BlockAssistant, BlockReasoning, BlockQuestion, BlockTool, BlockNotice, BlockError}, b.Kind) {
		return fmt.Errorf("block %s has invalid kind %q", b.ID, b.Kind)
	}
	if b.Status == BlockStatusRunning && !slices.Contains([]BlockKind{BlockAssistant, BlockReasoning, BlockTool}, b.Kind) {
		return fmt.Errorf("%s block %s cannot be running", b.Kind, b.ID)
	}
	if slices.Contains([]BlockKind{BlockUser, BlockQuestion, BlockNotice}, b.Kind) && b.Status != BlockStatusCompleted {
		return fmt.Errorf("%s block %s must be completed", b.Kind, b.ID)
	}
	return nil
}

func (b Block) validateEnvelope(completed bool) error {
	if err := b.validateStatus(completed); err != nil {
		return err
	}
	if b.Kind != BlockUser && len(b.Attachments) != 0 {
		return fmt.Errorf("%s block %s carries attachments", b.Kind, b.ID)
	}
	if b.Kind != BlockUser && b.UserPrompt != "" {
		return fmt.Errorf("%s block %s carries a user prompt", b.Kind, b.ID)
	}
	if b.Kind != BlockAssistant && b.Kind != BlockUser && len(b.Images) != 0 {
		return fmt.Errorf("%s block %s carries inline images", b.Kind, b.ID)
	}
	if b.Kind == BlockTool && !b.CreatedAt.IsZero() {
		return fmt.Errorf("tool block %s carries a message creation time", b.ID)
	}
	if b.Kind != BlockReasoning && b.Redacted {
		return fmt.Errorf("%s block %s is marked as redacted reasoning", b.Kind, b.ID)
	}
	if b.Kind != BlockNotice && b.DroppedMessages != 0 {
		return fmt.Errorf("%s block %s carries a dropped-message count", b.Kind, b.ID)
	}
	return nil
}

func (b Block) validateAttachments() error {
	for i, attachment := range b.Attachments {
		if err := attachment.Validate(); err != nil {
			return fmt.Errorf("block %s attachment %d: %w", b.ID, i+1, err)
		}
	}
	for i, image := range b.Images {
		if err := image.Validate(); err != nil {
			return fmt.Errorf("block %s inline image %d: %w", b.ID, i+1, err)
		}
	}
	return nil
}

func (i InlineImage) Validate() error {
	var problems []error
	if strings.TrimSpace(i.ID) == "" {
		problems = append(problems, errors.New("id is empty"))
	}
	if strings.TrimSpace(i.Name) == "" {
		problems = append(problems, errors.New("name is empty"))
	}
	if !authoring.IsImageMediaType(i.MIMEType) {
		problems = append(problems, errors.New("MIME type is not an image"))
	}
	if len(i.Data) == 0 {
		problems = append(problems, errors.New("data is empty"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("inline image: %w", err)
	}
	return nil
}

func (b Block) validateProjection() error {
	switch b.Kind {
	case BlockQuestion:
		return b.validateQuestionProjection()
	case BlockTool:
		return b.validateToolProjection()
	default:
		if b.Question != nil || b.Record != nil {
			return fmt.Errorf("%s block %s carries a question projection", b.Kind, b.ID)
		}
		if b.Tool != nil {
			return fmt.Errorf("%s block %s carries a tool projection", b.Kind, b.ID)
		}
	}
	return nil
}

func (b Block) validateQuestionProjection() error {
	if (b.Question == nil) == (b.Record == nil) {
		return fmt.Errorf("question block %s needs either an open question or its record", b.ID)
	}
	if b.Record != nil {
		if err := b.Record.Validate(); err != nil {
			return fmt.Errorf("block %s: %w", b.ID, err)
		}
		return nil
	}
	if b.Question.ItemID != b.ID {
		return fmt.Errorf("question block %s carries item id %s", b.ID, b.Question.ItemID)
	}
	if err := b.Question.Validate(); err != nil {
		return fmt.Errorf("block %s: %w", b.ID, err)
	}
	return nil
}

func (b Block) validateToolProjection() error {
	if b.Tool == nil {
		return fmt.Errorf("tool block %s has no tool projection", b.ID)
	}
	if err := b.Tool.Validate(); err != nil {
		return fmt.Errorf("block %s: %w", b.ID, err)
	}
	want := b.Tool.Status.BlockStatus()
	if b.Status != want {
		return fmt.Errorf("block %s is %s while its tool is %s", b.ID, b.Status, b.Tool.Status)
	}
	return nil
}

func (t ToolStatus) BlockStatus() BlockStatus {
	switch t {
	case ToolRunning:
		return BlockStatusRunning
	case ToolOK:
		return BlockStatusCompleted
	default:
		return BlockStatusIncomplete
	}
}

func validateInterruptItem(interrupt Interrupt, block Block) error {
	itemID := interrupt.Target().ItemID
	if block.ID != itemID {
		return fmt.Errorf("interrupt item %s resolved to block %s", itemID, block.ID)
	}
	if runID := interrupt.Target().RunID; block.RunID != runID {
		return fmt.Errorf("interrupt item %s belongs to run %s, not %s", itemID, runID, block.RunID)
	}
	switch item := interrupt.(type) {
	case Approval:
		if block.Kind != BlockTool || block.Status != BlockStatusRunning || block.Tool == nil {
			return fmt.Errorf("approval item %s is not a running tool", itemID)
		}
		if !block.Tool.sameInvocation(*item.Tool) {
			return fmt.Errorf("approval item %s differs from its tool block", itemID)
		}
	case Question:
		if block.Kind != BlockQuestion || block.Status != BlockStatusCompleted || block.Question == nil {
			return fmt.Errorf("question item %s is not a completed question", itemID)
		}
		if !block.Question.Equal(item) {
			return fmt.Errorf("question item %s differs from its question block", itemID)
		}
	default:
		return fmt.Errorf("interrupt item %s has unsupported type %T", itemID, interrupt)
	}
	return nil
}
