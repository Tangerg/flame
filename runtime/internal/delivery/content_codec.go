package delivery

import (
	"encoding/base64"
	"errors"
	"fmt"
	"mime"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type contentDecodeError struct {
	field  string
	detail string
}

func decodeContent(encoded protocol.ContentBlock) (transcript.ContentBlock, *contentDecodeError) {
	block := transcript.ContentBlock{Text: encoded.Text, Label: encoded.Label, Name: encoded.Name, Citations: encoded.Citations}
	switch encoded.Type {
	case protocol.ContentBlockText:
		block.Kind = transcript.TextContent
	case protocol.ContentBlockImage:
		block.Kind = transcript.ImageContent
	case protocol.ContentBlockAttachment:
		block.Kind = transcript.AttachmentContent
	case protocol.ContentBlockReference:
		block.Kind = transcript.ReferenceContent
	default:
		return transcript.ContentBlock{}, &contentDecodeError{field: wireContentField(transcript.ContentKindField), detail: "must be text, image, attachment or reference"}
	}
	if encoded.Mime != "" {
		mediaType, params, err := mime.ParseMediaType(encoded.Mime)
		if err != nil {
			return transcript.ContentBlock{}, &contentDecodeError{field: wireContentField(transcript.ContentMediaTypeField), detail: fmt.Sprintf("must be a valid MIME type, got %q", encoded.Mime)}
		}
		block.MediaType = mime.FormatMediaType(mediaType, params)
	}
	if encoded.Data != "" {
		data, err := base64.StdEncoding.DecodeString(encoded.Data)
		if err != nil {
			return transcript.ContentBlock{}, &contentDecodeError{field: wireContentField(transcript.ContentBytesField), detail: "must be valid base64"}
		}
		block.Bytes = data
	}
	if err := block.Validate(); err != nil {
		invalid, ok := errors.AsType[*transcript.ContentError](err)
		if !ok {
			return transcript.ContentBlock{}, &contentDecodeError{field: wireContentField(transcript.ContentKindField), detail: err.Error()}
		}
		return transcript.ContentBlock{}, &contentDecodeError{field: wireContentField(invalid.Field), detail: invalid.Detail}
	}
	return block, nil
}

func wireContentField(field transcript.ContentField) string {
	switch field {
	case transcript.ContentTextField:
		return "text"
	case transcript.ContentMediaTypeField:
		return "mime"
	case transcript.ContentBytesField:
		return "data"
	case transcript.ContentCitationsField:
		return "citations"
	case transcript.ContentLabelField:
		return "label"
	default:
		return "type"
	}
}

func artifactBlock(block transcript.ContentBlock) protocol.ArtifactInput {
	switch block.Kind {
	case transcript.TextContent:
		return protocol.ArtifactInput{Type: protocol.ContentBlockText, Text: block.Text}
	case transcript.ImageContent:
		return protocol.ArtifactInput{Type: protocol.ContentBlockImage, Name: block.Name, Label: block.Label, Mime: block.MediaType, Data: base64.StdEncoding.EncodeToString(block.Bytes)}
	case transcript.AttachmentContent:
		return protocol.ArtifactInput{Type: protocol.ContentBlockAttachment, Name: block.Name, Mime: block.MediaType, Data: base64.StdEncoding.EncodeToString(block.Bytes)}
	case transcript.ReferenceContent:
		return protocol.ArtifactInput{Type: protocol.ContentBlockReference, Label: block.Label, Text: block.Text}
	default:
		panic(fmt.Sprintf("delivery: unknown content kind %q", block.Kind))
	}
}

func artifactInput(content []transcript.ContentBlock) []protocol.ArtifactInput {
	var blocks []protocol.ArtifactInput
	for _, block := range content {
		blocks = append(blocks, artifactBlock(block))
	}
	return blocks
}
