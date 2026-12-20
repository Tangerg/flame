// Package transcriptjson is the durable representation of message blocks shared
// by history Items, command receipts and executor checkpoints.
package transcriptjson

import (
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/scope/core/content"
)

type imageData []byte

// Even the strict base64 decoder skips line breaks. The encoded length catches
// them without re-encoding the image.
func (d *imageData) UnmarshalText(text []byte) error {
	decoded, err := base64.StdEncoding.Strict().AppendDecode(nil, text)
	if err != nil {
		return err
	}
	if len(text) != base64.StdEncoding.EncodedLen(len(decoded)) {
		return errors.New("image data contains a line break")
	}
	*d = decoded
	return nil
}

type inputBlock struct {
	Kind      transcript.ContentKind `json:"kind"`
	Text      string                 `json:"text,omitempty"`
	MediaType string                 `json:"mediaType,omitempty"`
	Data      imageData              `json:"data,omitempty"`
	Label     string                 `json:"label,omitempty"`
	Name      string                 `json:"name,omitempty"`
}

func capture(block transcript.ContentBlock) inputBlock {
	return inputBlock{Kind: block.Kind, Text: block.Text, MediaType: block.MediaType, Data: block.Bytes, Label: block.Label, Name: block.Name}
}

func (b inputBlock) block() transcript.ContentBlock {
	return transcript.ContentBlock{Kind: b.Kind, Text: b.Text, MediaType: b.MediaType, Bytes: b.Data, Label: b.Label, Name: b.Name}
}

type Input []inputBlock

func CaptureInput(blocks []transcript.ContentBlock) (Input, error) {
	input := make(Input, len(blocks))
	for i, block := range blocks {
		if err := block.ValidateUserInput(); err != nil {
			return nil, fmt.Errorf("content %d: %w", i, err)
		}
		input[i] = capture(block)
	}
	return input, nil
}

func (input Input) Blocks() []transcript.ContentBlock {
	blocks := make([]transcript.ContentBlock, len(input))
	for i, block := range input {
		blocks[i] = block.block()
	}
	return blocks
}

type messageBlock struct {
	Citations []content.Citation `json:"citations,omitempty"`
	inputBlock
}

type Message []messageBlock

func CaptureMessage(blocks []transcript.ContentBlock) Message {
	message := make(Message, len(blocks))
	for i, block := range blocks {
		message[i] = messageBlock{Citations: block.Citations, inputBlock: capture(block)}
	}
	return message
}

func (message Message) Blocks() []transcript.ContentBlock {
	blocks := make([]transcript.ContentBlock, len(message))
	for i, block := range message {
		blocks[i] = block.block()
		blocks[i].Citations = block.Citations
	}
	return blocks
}
