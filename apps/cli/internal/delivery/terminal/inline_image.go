package terminal

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/kit"
)

type inlineImage struct {
	kit.Image
	data []byte
}

func (t *transcriptView) presentImage(image conversation.InlineImage) grid.Drawable {
	visual := kit.Image{Alt: inlineImageLabel(image), Theme: t.theme}
	cell, ok := t.media.runtime.Images().LiveCell()
	if !ok {
		return visual
	}
	visual.Cell = cell
	return &inlineImage{Image: visual, data: bytes.Clone(image.Data)}
}

func (t *transcriptView) prepareImage(id base.BlockID, pending *inlineImage) {
	entry := t.entries[id]
	label := pending.Alt
	data := pending.data
	pending.data = nil
	finish := func(err error) {
		if err != nil {
			entry.content = presentError(t.theme, fmt.Sprintf("%s: %v", label, err))
		}
		t.projectEntry(id)
	}
	set, err := t.media.runtime.PrepareImages(program.ImageBatch{
		Keys: []string{label},
		PNG:  func(context.Context, string) ([]byte, error) { return normalizePNG(data) },
		Ready: func(images []program.PreparedImage, err error) {
			if err != nil {
				finish(err)
				return
			}
			result := images[0]
			pending.Of, pending.Placement = result.Resource, result.Placement
			finish(result.Err)
		},
	})
	if err != nil {
		finish(err)
		return
	}
	entry.images = set
}

func inlineImageLabel(image conversation.InlineImage) string {
	return fmt.Sprintf("@ %s (%s, %d bytes)", image.Name, image.MIMEType, len(image.Data))
}

func normalizePNG(data []byte) ([]byte, error) {
	if _, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
		return data, nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode inline image: %w", err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, decoded); err != nil {
		return nil, fmt.Errorf("encode inline image as PNG: %w", err)
	}
	return encoded.Bytes(), nil
}
