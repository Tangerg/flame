package authoring

import (
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

// A retry must use the captured attachment bytes even if the local files have changed.
func (m Message) ValidateAttachmentContent(attachments []protocol.ContentBlock) error {
	if len(attachments) != len(m.Attachments) {
		return fmt.Errorf("%w: attachment count does not match message", ErrCommandInputUnavailable)
	}
	if len(attachments) == 0 && !m.HasTextInput() {
		return fmt.Errorf("%w: message is empty", ErrCommandInputUnavailable)
	}
	for i, attachment := range m.Attachments {
		block := attachments[i]
		if block.Type != attachment.Kind || (block.Type == protocol.ContentBlockImage && block.Mime != attachment.MimeType) {
			return fmt.Errorf("%w: attachment %d does not match message", ErrCommandInputUnavailable, i+1)
		}
		if err := protocol.ValidateWireTree(block); err != nil {
			return fmt.Errorf("%w: attachment %d: %w", ErrCommandInputUnavailable, i+1, err)
		}
	}
	return nil
}

func (m Message) InputWithAttachments(attachments []protocol.ContentBlock) ([]protocol.ContentBlock, error) {
	if err := m.ValidateAttachmentContent(attachments); err != nil {
		return nil, err
	}
	input := make([]protocol.ContentBlock, 0, 1+len(attachments))
	if m.HasTextInput() {
		input = append(input, protocol.ContentBlock{Type: protocol.ContentBlockText, Text: m.Text})
	}
	return append(input, attachments...), nil
}
