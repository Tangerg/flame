package runtimefixture

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (*Runtime) CaptureAttachments(ctx context.Context, message authoring.Message) ([]protocol.ContentBlock, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if err := message.ValidateForSend(); err != nil {
		return nil, err
	}
	var attachments []protocol.ContentBlock
	for _, attachment := range message.Attachments {
		block := protocol.ContentBlock{Type: attachment.Kind}
		if attachment.Kind == protocol.ContentBlockImage {
			block.Mime, block.Data = attachment.MimeType, "AA=="
		} else {
			block.Text = attachment.Name
		}
		attachments = append(attachments, block)
	}
	return attachments, nil
}
