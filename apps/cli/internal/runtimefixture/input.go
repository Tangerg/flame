package runtimefixture

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (*Runtime) PrepareInput(ctx context.Context, message authoring.Message) ([]protocol.ContentBlock, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if err := message.ValidateForSend(); err != nil {
		return nil, err
	}
	if len(message.Attachments) == 0 {
		return nil, nil
	}
	var input []protocol.ContentBlock
	if message.HasTextInput() {
		input = append(input, protocol.ContentBlock{Type: protocol.ContentBlockText, Text: message.Text})
	}
	for _, attachment := range message.Attachments {
		block := protocol.ContentBlock{Type: attachment.Kind}
		if attachment.Kind == protocol.ContentBlockImage {
			block.Mime, block.Data = attachment.MimeType, "AA=="
		} else {
			block.Text = attachment.Name
		}
		input = append(input, block)
	}
	return input, nil
}
