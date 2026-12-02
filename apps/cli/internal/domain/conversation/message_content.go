package conversation

import (
	"encoding/base64"
	"fmt"
	"mime"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

// The terminal has no reference chips, so a reference reads as its label above
// the text the model received.
func ReferenceText(block protocol.ContentBlock) string {
	return "Reference: " + block.Label + "\n" + block.Text
}

func (b *Block) SetMessageContent(content []protocol.ContentBlock) error {
	var prose strings.Builder
	textParts := make([]string, 0, len(content))
	var attachments []authoring.Attachment
	images := make([]InlineImage, 0, len(content))
	for index, block := range content {
		switch block.Type {
		case protocol.ContentBlockText:
			if b.Kind == BlockAssistant {
				// Runtime streams prose verbatim. References and citations can follow it at completion.
				prose.WriteString(block.Text)
			} else {
				textParts = append(textParts, block.Text)
			}
			for _, citation := range block.Citations {
				source := citation.Source.Value
				if citation.Title != "" {
					source = citation.Title + " · " + source
				}
				if citation.Quote != "" {
					source += "\n" + citation.Quote
				}
				textParts = append(textParts, source)
			}
		case protocol.ContentBlockReference:
			textParts = append(textParts, ReferenceText(block))
		case protocol.ContentBlockImage:
			data, err := base64.StdEncoding.DecodeString(block.Data)
			if err != nil {
				return fmt.Errorf("item %s image %d: decode base64: %w", b.ID, index+1, err)
			}
			name := "image"
			if extensions, _ := mime.ExtensionsByType(block.Mime); len(extensions) != 0 {
				name += extensions[0]
			} else if subtype := strings.TrimPrefix(block.Mime, "image/"); subtype != block.Mime && subtype != "" {
				name += "." + filepath.Base(subtype)
			}
			imageID := fmt.Sprintf("%s:image:%d", b.ID, index)
			if b.Kind == BlockUser {
				attachments = append(attachments, authoring.Attachment{
					ID: imageID, Kind: protocol.ContentBlockImage,
					Name: name, MimeType: block.Mime, Size: int64(len(data)),
				})
			}
			images = append(images, InlineImage{
				ID: imageID, Name: name, MIMEType: block.Mime, Data: data,
			})
		default:
			return fmt.Errorf("item %s content %d has unsupported type %q", b.ID, index+1, block.Type)
		}
	}
	if prose.Len() != 0 {
		textParts = slices.Insert(textParts, 0, prose.String())
	}
	b.Text = strings.Join(textParts, "\n\n")
	b.Attachments, b.Images = attachments, images
	return nil
}
