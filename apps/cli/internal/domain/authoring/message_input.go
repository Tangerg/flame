package authoring

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// ValidateInput checks that the uploaded attachments are those of the message.
func (m Message) ValidateInput(attachments []protocol.InputBlock) error {
	if len(attachments) != len(m.Attachments) {
		return fmt.Errorf("message has %d attachments, %d are uploaded", len(m.Attachments), len(attachments))
	}
	for i, attachment := range attachments {
		if attachment.Kind != m.Attachments[i].Kind {
			return fmt.Errorf("uploaded attachment %d does not match the message", i+1)
		}
		if err := protocol.ValidateWireTree(attachment); err != nil {
			return fmt.Errorf("uploaded attachment %d: %w", i+1, err)
		}
	}
	return nil
}

// Input is what the model gets of the message.
func (m Message) Input(attachments []protocol.InputBlock) []protocol.InputBlock {
	input := make([]protocol.InputBlock, 0, 1+len(attachments))
	if m.HasTextInput() {
		input = append(input, protocol.InputBlock{Kind: protocol.InputText, Text: m.Text})
	}
	return append(input, attachments...)
}
